package whatsapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/media"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// MediaSendRequest agrupa os parâmetros para upload e envio de uma mídia preparada.
type MediaSendRequest struct {
	To       types.JID
	Prepared *media.PreparedMedia
	Caption  string
	ReplyTo  *db.Message
}

// WhatsAppUploadMediaType mapeia o tipo de mídia interno para o tipo de upload do whatsmeow.
// Figurinhas individuais utilizam whatsmeow.MediaImage no protocolo do WhatsApp (nunca MediaStickerPack).
func WhatsAppUploadMediaType(mediaType string) (whatsmeow.MediaType, error) {
	switch mediaType {
	case db.MediaTypeImage:
		return whatsmeow.MediaImage, nil
	case db.MediaTypeSticker:
		return whatsmeow.MediaImage, nil
	case db.MediaTypeVideo:
		return whatsmeow.MediaVideo, nil
	default:
		return "", fmt.Errorf("tipo de mídia não suportado para envio: %q", mediaType)
	}
}

// BuildOutgoingMediaWhatsAppMessage constrói o payload waE2E.Message para imagem, figurinha ou vídeo/GIF.
func BuildOutgoingMediaWhatsAppMessage(
	prepared *media.PreparedMedia,
	upload whatsmeow.UploadResponse,
	caption string,
	to types.JID,
	myID *types.JID,
	replyTo *db.Message,
) (*waE2E.Message, error) {
	if prepared == nil || len(prepared.Data) == 0 {
		return nil, fmt.Errorf("mídia preparada inválida ou vazia para envio")
	}

	ctxInfo := BuildReplyContextInfo(to, myID, replyTo)
	fileLen := upload.FileLength
	if fileLen == 0 {
		fileLen = uint64(len(prepared.Data))
	}

	switch prepared.MediaType {
	case db.MediaTypeImage:
		mime := prepared.MimeType
		if mime == "" {
			mime = "image/jpeg"
		}
		imgMsg := &waE2E.ImageMessage{
			URL:           proto.String(upload.URL),
			DirectPath:    proto.String(upload.DirectPath),
			MediaKey:      upload.MediaKey,
			FileEncSHA256: upload.FileEncSHA256,
			FileSHA256:    upload.FileSHA256,
			FileLength:    proto.Uint64(fileLen),
			Mimetype:      proto.String(mime),
		}
		if caption != "" {
			imgMsg.Caption = proto.String(caption)
		}
		if prepared.Width > 0 {
			imgMsg.Width = proto.Uint32(uint32(prepared.Width))
		}
		if prepared.Height > 0 {
			imgMsg.Height = proto.Uint32(uint32(prepared.Height))
		}
		if len(prepared.JPEGThumbnail) > 0 {
			imgMsg.JPEGThumbnail = prepared.JPEGThumbnail
		}
		if ctxInfo != nil {
			imgMsg.ContextInfo = ctxInfo
		}
		return &waE2E.Message{ImageMessage: imgMsg}, nil

	case db.MediaTypeSticker:
		stkMsg := &waE2E.StickerMessage{
			URL:           proto.String(upload.URL),
			DirectPath:    proto.String(upload.DirectPath),
			MediaKey:      upload.MediaKey,
			FileEncSHA256: upload.FileEncSHA256,
			FileSHA256:    upload.FileSHA256,
			FileLength:    proto.Uint64(fileLen),
			Mimetype:      proto.String("image/webp"),
			IsAnimated:    proto.Bool(prepared.IsAnimated),
		}
		if prepared.Width > 0 {
			stkMsg.Width = proto.Uint32(uint32(prepared.Width))
		}
		if prepared.Height > 0 {
			stkMsg.Height = proto.Uint32(uint32(prepared.Height))
		}
		if len(prepared.PNGThumbnail) > 0 {
			stkMsg.PngThumbnail = prepared.PNGThumbnail
		}
		if ctxInfo != nil {
			stkMsg.ContextInfo = ctxInfo
		}
		return &waE2E.Message{StickerMessage: stkMsg}, nil

	case db.MediaTypeVideo:
		mime := prepared.MimeType
		if mime == "" {
			mime = "video/mp4"
		}
		vidMsg := &waE2E.VideoMessage{
			URL:              proto.String(upload.URL),
			DirectPath:       proto.String(upload.DirectPath),
			MediaKey:         upload.MediaKey,
			FileEncSHA256:    upload.FileEncSHA256,
			FileSHA256:       upload.FileSHA256,
			FileLength:       proto.Uint64(fileLen),
			StreamingSidecar: upload.StreamingSidecar,
			Mimetype:         proto.String(mime),
		}
		if caption != "" {
			vidMsg.Caption = proto.String(caption)
		}
		if prepared.Width > 0 {
			vidMsg.Width = proto.Uint32(uint32(prepared.Width))
		}
		if prepared.Height > 0 {
			vidMsg.Height = proto.Uint32(uint32(prepared.Height))
		}
		if prepared.Seconds > 0 {
			vidMsg.Seconds = proto.Uint32(uint32(prepared.Seconds))
		}
		if prepared.IsAnimated {
			vidMsg.GifPlayback = proto.Bool(true)
		}
		if len(prepared.JPEGThumbnail) > 0 {
			vidMsg.JPEGThumbnail = prepared.JPEGThumbnail
		}
		if ctxInfo != nil {
			vidMsg.ContextInfo = ctxInfo
		}
		return &waE2E.Message{VideoMessage: vidMsg}, nil

	default:
		return nil, fmt.Errorf("tipo de mídia não suportado para envio: %q", prepared.MediaType)
	}
}

// SendMedia faz o upload e envio de uma imagem, figurinha ou vídeo/GIF pelo whatsmeow e persiste localmente.
func (c *Client) SendMedia(ctx context.Context, req MediaSendRequest, cache *media.Cache) (*db.Message, error) {
	if c == nil || !c.IsConnected() {
		return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar")
	}

	if req.Prepared == nil || len(req.Prepared.Data) == 0 {
		return nil, fmt.Errorf("mídia preparada inválida ou vazia para envio")
	}

	appMediaType, err := WhatsAppUploadMediaType(req.Prepared.MediaType)
	if err != nil {
		return nil, err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		timeout := 90 * time.Second
		if req.Prepared.MediaType == db.MediaTypeVideo {
			timeout = 4 * time.Minute
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	c.mu.RLock()
	cli := c.cli
	c.mu.RUnlock()
	if cli == nil {
		return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar")
	}

	upResp, err := cli.Upload(ctx, req.Prepared.Data, appMediaType)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "websocket") {
			return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar (%w)", err)
		}
		return nil, fmt.Errorf("erro ao fazer upload da mídia via whatsmeow: %w", err)
	}

	var myID *types.JID
	myJID := ""
	if cli.Store != nil && cli.Store.ID != nil {
		myID = cli.Store.ID
		myJID = cli.Store.ID.String()
	}

	waMsg, err := BuildOutgoingMediaWhatsAppMessage(req.Prepared, upResp, req.Caption, req.To, myID, req.ReplyTo)
	if err != nil {
		return nil, err
	}

	resp, err := cli.SendMessage(ctx, req.To, waMsg)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "websocket") {
			return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar (%w)", err)
		}
		return nil, fmt.Errorf("erro ao enviar mídia via whatsmeow: %w", err)
	}

	replyToID, replyToSender, replyToText := c.resolveOutgoingReplyFields(req.To, req.ReplyTo)

	msg := &db.Message{
		ID:            resp.ID,
		ChatJID:       req.To.String(),
		SenderJID:     myJID,
		SenderName:    "Você",
		Text:          extractText(waMsg),
		Timestamp:     resp.Timestamp,
		IsFromMe:      true,
		Status:        "SENT",
		ReplyToID:     replyToID,
		ReplyToSender: replyToSender,
		ReplyToText:   replyToText,
	}
	populateMediaMetadata(msg, waMsg)
	if len(msg.MediaThumbnail) == 0 && len(req.Prepared.PNGThumbnail) > 0 {
		msg.MediaThumbnail = req.Prepared.PNGThumbnail
	}

	if cache != nil {
		if localPath, saveErr := cache.Save(msg, req.Prepared.Data); saveErr == nil {
			msg.MediaLocalPath = localPath
		}
	}

	if c.store != nil {
		_ = c.store.SaveMessage(msg)
		resolvedName := ""
		if req.To.Server != types.GroupServer {
			resolvedName = c.ResolveContactName(req.To)
		}
		_ = c.store.UpdateChatLastMessage(req.To.String(), resolvedName, msg.Text, resp.Timestamp, false, true)
	}

	return msg, nil
}
