package bot

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	defaultDeyeSlave      byte    = 1
	defaultDeyeGridReg    uint16  = 150
	defaultDeyeGridOnV    float64 = 55
	defaultDeyeGridOffV   float64 = 45
	defaultDeyeTimeout            = 10 * time.Second
	defaultDeyeRetryCount         = 2
	defaultDeyeRetryDelay         = time.Second
	solarmanHeaderLen             = 11
	solarmanTailLen               = 2
	solarmanModbusOffset          = 25
	gridVoltageScale              = 0.1
)

// DeyeGridChecker reads grid voltage from a Deye/Solarman Wi-Fi logger.
// ICMP/TCP reachability of the dongle is not enough: it can stay online on
// backup power while the grid is down.
type DeyeGridChecker struct {
	Host     string
	Port     int
	SN       uint32
	SlaveID  byte
	RegAddr  uint16
	OnVolts  float64
	OffVolts float64
	Timeout  time.Duration
	seq      atomic.Uint32
}

func NewDeyeGridChecker(host string, port int, sn uint32, timeout time.Duration) *DeyeGridChecker {
	if timeout <= 0 {
		timeout = defaultDeyeTimeout
	}
	return &DeyeGridChecker{
		Host:     host,
		Port:     port,
		SN:       sn,
		SlaveID:  defaultDeyeSlave,
		RegAddr:  defaultDeyeGridReg,
		OnVolts:  defaultDeyeGridOnV,
		OffVolts: defaultDeyeGridOffV,
		Timeout:  timeout,
	}
}

func (c *DeyeGridChecker) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (c *DeyeGridChecker) Check() (Status, []string) {
	var err error
	var voltage float64
	var diagnostics []string
	for attempt := 1; attempt <= defaultDeyeRetryCount; attempt++ {
		voltage, err = c.readGridVoltage()
		if err == nil {
			break
		}
		if attempt < defaultDeyeRetryCount {
			message := fmt.Sprintf("Deye grid check %s attempt %d failed: %v; retrying", c.Addr(), attempt, err)
			log.Printf("%s", message)
			diagnostics = append(diagnostics, message)
			time.Sleep(defaultDeyeRetryDelay)
		}
	}
	if err != nil {
		message := fmt.Sprintf("Deye grid check %s failed after %d attempts: %v", c.Addr(), defaultDeyeRetryCount, err)
		log.Printf("%s", message)
		diagnostics = append(diagnostics, message)
		return StatusUnknown, diagnostics
	}
	if voltage >= c.OnVolts {
		return StatusConnected, diagnostics
	}
	if voltage <= c.OffVolts {
		return StatusDisconnected, diagnostics
	}
	return StatusUnknown, diagnostics
}

func (c *DeyeGridChecker) readGridVoltage() (float64, error) {
	conn, err := net.DialTimeout("tcp", c.Addr(), c.Timeout)
	if err != nil {
		return 0, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(c.Timeout)); err != nil {
		return 0, fmt.Errorf("deadline: %w", err)
	}

	seq := uint16(c.seq.Add(1) - 1)
	req := buildSolarmanV5Request(c.SN, c.SlaveID, c.RegAddr, 1, seq)
	if _, err := conn.Write(req); err != nil {
		return 0, fmt.Errorf("write: %w", err)
	}

	resp, err := readSolarmanFrame(conn)
	if err != nil {
		return 0, fmt.Errorf("read: %w", err)
	}
	return parseGridVoltage(resp)
}

func readSolarmanFrame(conn net.Conn) ([]byte, error) {
	header := make([]byte, solarmanHeaderLen)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	if header[0] != 0xA5 {
		return nil, fmt.Errorf("invalid start marker 0x%02X", header[0])
	}

	payloadLen := int(binary.LittleEndian.Uint16(header[1:3]))
	if payloadLen < 0 || payloadLen > 240 {
		return nil, fmt.Errorf("invalid payload length %d", payloadLen)
	}

	rest := make([]byte, payloadLen+solarmanTailLen)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return nil, fmt.Errorf("body: %w", err)
	}
	return append(header, rest...), nil
}

func buildSolarmanV5Request(sn uint32, slave byte, addr, count, seq uint16) []byte {
	modbusReq := make([]byte, 8)
	modbusReq[0] = slave
	modbusReq[1] = 0x03
	binary.BigEndian.PutUint16(modbusReq[2:4], addr)
	binary.BigEndian.PutUint16(modbusReq[4:6], count)
	crc := modbusCRC16(modbusReq[:6])
	binary.LittleEndian.PutUint16(modbusReq[6:8], crc)

	payload := make([]byte, 15)
	payload[0] = 0x02

	solarmanPayloadLen := uint16(len(payload) + len(modbusReq))

	frame := make([]byte, 36)
	frame[0] = 0xA5
	binary.LittleEndian.PutUint16(frame[1:3], solarmanPayloadLen)
	frame[3] = 0x10
	frame[4] = 0x45
	binary.LittleEndian.PutUint16(frame[5:7], seq)
	binary.LittleEndian.PutUint32(frame[7:11], sn)
	copy(frame[11:26], payload)
	copy(frame[26:34], modbusReq)

	var sum byte
	for _, b := range frame[1:34] {
		sum += b
	}
	frame[34] = sum
	frame[35] = 0x15
	return frame
}

func parseGridVoltage(resp []byte) (float64, error) {
	minLen := solarmanModbusOffset + 5 + solarmanTailLen
	if len(resp) < minLen {
		return 0, fmt.Errorf("short response (%d bytes): %x", len(resp), resp)
	}
	if resp[0] != 0xA5 || resp[len(resp)-1] != 0x15 {
		return 0, fmt.Errorf("invalid Solarman frame markers: %x", resp)
	}

	modbusResp := resp[solarmanModbusOffset : len(resp)-solarmanTailLen]
	if len(modbusResp) < 5 {
		return 0, fmt.Errorf("short Modbus response: %x", modbusResp)
	}
	if modbusResp[1]&0x80 != 0 {
		return 0, fmt.Errorf("modbus exception 0x%02X", modbusResp[2])
	}

	rawVal := binary.BigEndian.Uint16(modbusResp[3:5])
	return float64(rawVal) * gridVoltageScale, nil
}

func modbusCRC16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&0x0001 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}
