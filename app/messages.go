package bot

import (
	"fmt"
	"strconv"

	telebot "gopkg.in/telebot.v3"
)

type TelebotMessageService struct {
	bot *telebot.Bot
}

func NewTelebotMessageService(b *telebot.Bot) *TelebotMessageService {
	return &TelebotMessageService{bot: b}
}

func StatusMarkup() *telebot.ReplyMarkup {
	markup := &telebot.ReplyMarkup{}
	statusButton := markup.Data("Status", "status")
	markup.Inline(markup.Row(statusButton))
	return markup
}

func (s *TelebotMessageService) Send(chatID, text string) error {
	return s.send(chatID, text, StatusMarkup())
}

func (s *TelebotMessageService) SendToChannel(chatID, text string) error {
	return s.send(chatID, text)
}

func (s *TelebotMessageService) send(chatID, text string, options ...interface{}) error {
	if chatID == "" || text == "" {
		return nil
	}

	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid chat id %q: %w", chatID, err)
	}

	_, err = s.bot.Send(&telebot.Chat{ID: id}, text, options...)
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	return nil
}
