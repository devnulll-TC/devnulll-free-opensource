package service

import (
	"context"
	"errors"
	"fmt"

	"devnulll/internal/transport/botapi"
)

// Profile / BotCommand are a bot's Bot-API-editable identity (name, descriptions,
// command menu). The avatar is set separately via @BotFather (MTProto), not here.
type Profile = botapi.Profile
type BotCommand = botapi.BotCommand

// botToken resolves a bot's decrypted Bot API token (or an error if none).
func (s *Service) botToken(ctx context.Context, botID string) (string, error) {
	if s.tokens == nil {
		return "", errors.New("token store not wired")
	}
	b, err := s.store.LoadBot(ctx, botID)
	if err != nil {
		return "", err
	}
	if b.TokenRef == "" {
		return "", fmt.Errorf("bot %q has no token", botID)
	}
	return s.tokens.Get(ctx, b.TokenRef)
}

// BotToken returns a bot's decrypted Bot API token (it never enters the graph).
// The hosted edition uses it to hand the token to its server on deploy.
func (s *Service) BotToken(ctx context.Context, botID string) (string, error) {
	return s.botToken(ctx, botID)
}

// BotUsername resolves a bot's @username (without @) via the Bot API — needed to
// pick the bot in @BotFather's /setuserpic flow when setting its avatar.
func (s *Service) BotUsername(ctx context.Context, botID string) (string, error) {
	tok, err := s.botToken(ctx, botID)
	if err != nil {
		return "", err
	}
	return botapi.GetUsername(ctx, tok)
}

// BotStarBalance returns the bot's current withdrawable Telegram Stars balance.
func (s *Service) BotStarBalance(ctx context.Context, botID string) (int, error) {
	tok, err := s.botToken(ctx, botID)
	if err != nil {
		return 0, err
	}
	return botapi.GetStarBalance(ctx, tok)
}

// GetBotProfile reads the bot's current public identity from Telegram.
func (s *Service) GetBotProfile(ctx context.Context, botID string) (Profile, error) {
	tok, err := s.botToken(ctx, botID)
	if err != nil {
		return Profile{}, err
	}
	return botapi.GetProfile(ctx, tok)
}

// SetBotProfile writes the bot's public identity to Telegram.
func (s *Service) SetBotProfile(ctx context.Context, botID string, p Profile) error {
	tok, err := s.botToken(ctx, botID)
	if err != nil {
		return err
	}
	return botapi.SetProfile(ctx, tok, p)
}
