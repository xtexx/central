package bmatrix

import (
	"context"
	"crypto/sha256"
	"fmt"
	"mime"
	"strings"

	"github.com/matterbridge-org/matterbridge/bridge/helper"
	tgbotapi "github.com/matterbridge/telegram-bot-api/v6"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func (b *Bmatrix) importTelegramStickerPack(ctx context.Context, roomID id.RoomID, botToken string, source string) error {
	packSlug := strings.TrimPrefix(source, "https://t.me/addstickers/")
	packURL := fmt.Sprintf("https://t.me/addstickers/%s", packSlug)
	b.Log.Infof("Importing Telegram sticker pack %s to Matrix room %s", packSlug, roomID.String())
	b.mc.SendNotice(ctx, roomID, fmt.Sprintf("Importing Telegram sticker pack %s to Matrix room %s", packSlug, roomID.String()))
	tgBot, err := tgbotapi.NewBotAPIWithClient(botToken, tgbotapi.APIEndpoint, b.HttpClient)
	if err != nil {
		return err
	}

	pack, err := tgBot.GetStickerSet(tgbotapi.GetStickerSetConfig{Name: packSlug})
	if err != nil {
		return err
	}

	stateKey := fmt.Sprintf("telegram-%s", packSlug)

	// Upload pack avatar
	avatarURL := id.ContentURIString("")
	if pack.Thumbnail != nil {
		avatarURL, err = b.importTelegramFile(ctx, tgBot, pack.Thumbnail.FileID, nil, nil)
		if err != nil {
			return err
		}
	}

	// Upload stickers
	images := make(map[string]*event.ImagePackImage, len(pack.Stickers))
	for _, sticker := range pack.Stickers {
		imageHash := ""
		imageMime := ""
		imageUrl, err := b.importTelegramFile(ctx, tgBot, sticker.FileID, &imageHash, &imageMime)
		if err != nil {
			return err
		}
		image := event.ImagePackImage{
			URL:  imageUrl,
			Body: sticker.Emoji,
			Info: &event.FileInfo{
				MimeType:   imageMime,
				IsAnimated: sticker.IsAnimated,
				Width:      sticker.Width,
				Height:     sticker.Height,
				Size:       sticker.FileSize,
				BridgedSticker: &event.BridgedSticker{
					Network: "telegram",
					ID:      sticker.FileUniqueID,
					Emoji:   sticker.Emoji,
					PackURL: packURL,
				},
			},
		}
		images[imageHash] = &image
	}

	// Build pack metadata
	displayName := pack.Title
	if displayName == "" {
		displayName = pack.Name
	}
	packMetadata := event.ImagePackMetadata{
		DisplayName: displayName,
		AvatarURL:   avatarURL,
		Usage:       []event.ImagePackUsage{event.ImagePackUsageEmoji, event.ImagePackUsageSticker},
		Attribution: fmt.Sprintf("Imported from Telegram sticker pack '%s' by Matterbridge", packSlug),
		BridgedPack: &event.BridgedStickerPack{
			Network: "telegram",
			URL:     packURL,
		},
	}

	content := event.ImagePackEventContent{
		Images:   images,
		Metadata: packMetadata,
	}

	// Send state event
	_, err = b.mc.SendStateEvent(ctx, roomID, event.StateImagePack, stateKey, content)
	if err != nil {
		return fmt.Errorf("Failed to send state event: %w", err)
	}
	// Also send old event type for compatibility with older clients
	_, err = b.mc.SendStateEvent(ctx, roomID, event.StateUnstableImagePack, stateKey, content)
	if err != nil {
		return fmt.Errorf("Failed to send state event: %w", err)
	}

	b.Log.Infof("Imported Telegram sticker pack %s to Matrix room %s", packSlug, roomID.String())
	return nil
}

func (b *Bmatrix) importTelegramFile(ctx context.Context, tgBot *tgbotapi.BotAPI, fileID string, fileHash, fileMime *string) (id.ContentURIString, error) {
	directURL, err := tgBot.GetFileDirectURL(fileID)
	if err != nil {
		return "", err
	}
	urlParts := strings.Split(directURL, "/")
	fileName := urlParts[len(urlParts)-1]
	if !strings.HasSuffix(fileName, ".tgs") && !strings.HasSuffix(fileName, ".webp") && !strings.HasSuffix(fileName, ".webm") {
		fileName += ".webp"
	}

	// Download
	data, err := b.HttpGetBytes(directURL)
	if err != nil {
		return "", err
	}

	// Detect content type
	sp := strings.Split(fileName, ".")
	contentType := mime.TypeByExtension("." + sp[len(sp)-1])
	if fileMime != nil {
		*fileMime = contentType
	}

	// Convert tgs files
	isTgs := strings.HasSuffix(directURL, ".tgs") || contentType == "application/x-tgsticker"
	if isTgs {
		tgsConvertFormat := b.GetString("MediaConvertTgs")
		if tgsConvertFormat != "" {
			err = helper.CanConvertTgsToX()
			if err != nil {
				return "", fmt.Errorf("Lottie backend '%s' cannot convert .tgs files: %w", helper.LottieBackend(), err)
			}
			if !helper.SupportsFormat(tgsConvertFormat) {
				return "", fmt.Errorf("Lottie backend '%s' cannot convert .tgs files to '%s", helper.LottieBackend(), tgsConvertFormat)
			}
			err = helper.ConvertTgsToX(data, tgsConvertFormat, b.Log)
			if err != nil {
				return "", fmt.Errorf("Lottie backend '%s' failed to convert .tgs file: %w", helper.LottieBackend(), err)
			}
			contentType = fmt.Sprintf("image/%s", tgsConvertFormat)
			fileName += ".webp"
		}
	}

	hash := fmt.Sprintf("%x", sha256.Sum256(*data))
	if fileHash != nil {
		*fileHash = hash
	}

	mxcResp, err := b.mc.UploadBytesWithName(ctx, *data, contentType, fileName)
	if err != nil {
		return "", err
	}
	return mxcResp.ContentURI.CUString(), nil
}
