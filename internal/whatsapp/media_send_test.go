package whatsapp

import (
	"bytes"
	"testing"

	"zap_tui/internal/db"
	"zap_tui/internal/media"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func TestWhatsAppUploadMediaType(t *testing.T) {
	tests := []struct {
		name      string
		mediaType string
		want      whatsmeow.MediaType
		wantErr   bool
	}{
		{
			name:      "imagem usa MediaImage",
			mediaType: db.MediaTypeImage,
			want:      whatsmeow.MediaImage,
		},
		{
			name:      "figurinha individual usa MediaImage",
			mediaType: db.MediaTypeSticker,
			want:      whatsmeow.MediaImage,
		},
		{
			name:      "vídeo usa MediaVideo",
			mediaType: db.MediaTypeVideo,
			want:      whatsmeow.MediaVideo,
		},
		{
			name:      "tipo vazio retorna erro",
			mediaType: "",
			wantErr:   true,
		},
		{
			name:      "tipo desconhecido retorna erro",
			mediaType: "audio",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := WhatsAppUploadMediaType(tt.mediaType)
			if (err != nil) != tt.wantErr {
				t.Fatalf("WhatsAppUploadMediaType(%q) error = %v, wantErr %v", tt.mediaType, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("WhatsAppUploadMediaType(%q) = %q, want %q", tt.mediaType, got, tt.want)
			}
		})
	}
}

func TestBuildOutgoingMediaWhatsAppMessage(t *testing.T) {
	myID := types.JID{User: "5511999990000", Device: 7, Server: types.DefaultUserServer}
	peerJID := types.NewJID("5511888887777", types.DefaultUserServer)
	groupJID := types.NewJID("1203630283921", types.GroupServer)
	memberJID := types.NewJID("5511777776666", types.DefaultUserServer)

	baseUpload := whatsmeow.UploadResponse{
		URL:              "https://mmg.whatsapp.net/o1/v/t62/media",
		DirectPath:       "/o1/v/t62/media",
		MediaKey:         []byte{1, 2, 3, 4},
		FileEncSHA256:    []byte{5, 6, 7, 8},
		FileSHA256:       []byte{9, 10, 11, 12},
		FileLength:       4321,
		StreamingSidecar: []byte{13, 14, 15, 16},
	}
	jpegThumb := []byte{0xff, 0xd8, 0xff, 0xe0}
	pngThumb := []byte{0x89, 0x50, 0x4e, 0x47}
	rawBytes := []byte("dados-binarios-de-midia")

	t.Run("erros de validação", func(t *testing.T) {
		tests := []struct {
			name     string
			prepared *media.PreparedMedia
		}{
			{name: "prepared nil", prepared: nil},
			{name: "Data vazio", prepared: &media.PreparedMedia{MediaType: db.MediaTypeImage}},
			{name: "MediaType desconhecido", prepared: &media.PreparedMedia{MediaType: "document", Data: rawBytes}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := BuildOutgoingMediaWhatsAppMessage(tc.prepared, baseUpload, "", peerJID, &myID, nil); err == nil {
					t.Fatalf("esperava erro para caso %q", tc.name)
				}
			})
		}
	})

	t.Run("ImageMessage variações", func(t *testing.T) {
		tests := []struct {
			name        string
			prepared    *media.PreparedMedia
			upload      whatsmeow.UploadResponse
			caption     string
			to          types.JID
			replyTo     *db.Message
			wantMime    string
			wantLen     uint64
			wantPartic  string
			wantStanza  string
			wantText    string
			wantNoThumb bool
		}{
			{
				name: "com legenda, dimensões, JPEGThumbnail e reply 1:1",
				prepared: &media.PreparedMedia{
					MediaType:     db.MediaTypeImage,
					MimeType:      "image/png",
					Data:          rawBytes,
					Width:         1024,
					Height:        768,
					JPEGThumbnail: jpegThumb,
				},
				upload:  baseUpload,
				caption: "olha essa foto",
				to:      peerJID,
				replyTo: &db.Message{
					ID:        "IMG_REPLY_1",
					SenderJID: peerJID.String(),
					Text:      "manda aí",
				},
				wantMime:   "image/png",
				wantLen:    4321,
				wantPartic: peerJID.ToNonAD().String(),
				wantStanza: "IMG_REPLY_1",
				wantText:   "📷 olha essa foto",
			},
			{
				name: "sem legenda, mime fallback, FileLength fallback e reply em grupo",
				prepared: &media.PreparedMedia{
					MediaType: db.MediaTypeImage,
					Data:      rawBytes,
				},
				upload: func() whatsmeow.UploadResponse {
					u := baseUpload
					u.FileLength = 0
					return u
				}(),
				caption: "",
				to:      groupJID,
				replyTo: &db.Message{
					ID:        "IMG_REPLY_GRP",
					SenderJID: memberJID.String(),
					Text:      "foto do grupo?",
				},
				wantMime:    "image/jpeg",
				wantLen:     uint64(len(rawBytes)),
				wantPartic:  memberJID.ToNonAD().String(),
				wantStanza:  "IMG_REPLY_GRP",
				wantText:    "📷 [Foto]",
				wantNoThumb: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				waMsg, err := BuildOutgoingMediaWhatsAppMessage(tc.prepared, tc.upload, tc.caption, tc.to, &myID, tc.replyTo)
				if err != nil {
					t.Fatalf("erro inesperado: %v", err)
				}
				img := waMsg.GetImageMessage()
				if img == nil {
					t.Fatalf("esperava ImageMessage não-nulo")
				}
				if img.GetURL() != tc.upload.URL || img.GetDirectPath() != tc.upload.DirectPath {
					t.Errorf("URL/DirectPath divergentes")
				}
				if !bytes.Equal(img.GetMediaKey(), tc.upload.MediaKey) ||
					!bytes.Equal(img.GetFileEncSHA256(), tc.upload.FileEncSHA256) ||
					!bytes.Equal(img.GetFileSHA256(), tc.upload.FileSHA256) {
					t.Errorf("chaves/hashes divergentes")
				}
				if img.GetMimetype() != tc.wantMime {
					t.Errorf("Mimetype = %q, want %q", img.GetMimetype(), tc.wantMime)
				}
				if img.GetFileLength() != tc.wantLen {
					t.Errorf("FileLength = %d, want %d", img.GetFileLength(), tc.wantLen)
				}
				if tc.caption == "" && img.Caption != nil {
					t.Errorf("esperava Caption nil quando caption vazia, got %q", img.GetCaption())
				}
				if tc.caption != "" && img.GetCaption() != tc.caption {
					t.Errorf("Caption = %q, want %q", img.GetCaption(), tc.caption)
				}
				if tc.prepared.Width > 0 && int(img.GetWidth()) != tc.prepared.Width {
					t.Errorf("Width = %d, want %d", img.GetWidth(), tc.prepared.Width)
				}
				if tc.prepared.Height > 0 && int(img.GetHeight()) != tc.prepared.Height {
					t.Errorf("Height = %d, want %d", img.GetHeight(), tc.prepared.Height)
				}
				if tc.wantNoThumb && len(img.GetJPEGThumbnail()) != 0 {
					t.Errorf("esperava JPEGThumbnail vazio")
				}
				if !tc.wantNoThumb && !bytes.Equal(img.GetJPEGThumbnail(), jpegThumb) {
					t.Errorf("JPEGThumbnail divergente")
				}
				ci := img.GetContextInfo()
				if ci == nil || ci.GetStanzaID() != tc.wantStanza || ci.GetParticipant() != tc.wantPartic {
					t.Errorf("ContextInfo inesperado: %+v", ci)
				}
				assertMediaRoundTrip(t, waMsg, db.MediaTypeImage, tc.wantMime, tc.wantLen, tc.wantText, tc.prepared.Width, tc.prepared.Height, 0, false, img.GetJPEGThumbnail())
			})
		}
	})

	t.Run("StickerMessage estática e animada", func(t *testing.T) {
		tests := []struct {
			name       string
			isAnimated bool
			replyTo    *db.Message
			wantPartic string
		}{
			{
				name:       "estática sem reply",
				isAnimated: false,
			},
			{
				name:       "animada com reply à própria mensagem",
				isAnimated: true,
				replyTo: &db.Message{
					ID:       "STK_REPLY_ME",
					Text:     "olha isso",
					IsFromMe: true,
				},
				wantPartic: "5511999990000@s.whatsapp.net",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				prepared := &media.PreparedMedia{
					MediaType:    db.MediaTypeSticker,
					MimeType:     "image/png", // deve ser sempre forçado para image/webp
					Data:         rawBytes,
					Width:        512,
					Height:       512,
					IsAnimated:   tc.isAnimated,
					PNGThumbnail: pngThumb,
				}
				waMsg, err := BuildOutgoingMediaWhatsAppMessage(prepared, baseUpload, "ignorar legenda", peerJID, &myID, tc.replyTo)
				if err != nil {
					t.Fatalf("erro inesperado: %v", err)
				}
				stk := waMsg.GetStickerMessage()
				if stk == nil {
					t.Fatalf("esperava StickerMessage não-nulo")
				}
				if stk.GetMimetype() != "image/webp" {
					t.Errorf("Mimetype = %q, want %q", stk.GetMimetype(), "image/webp")
				}
				if stk.GetIsAnimated() != tc.isAnimated {
					t.Errorf("IsAnimated = %v, want %v", stk.GetIsAnimated(), tc.isAnimated)
				}
				if stk.GetWidth() != 512 || stk.GetHeight() != 512 {
					t.Errorf("dimensões = %dx%d, want 512x512", stk.GetWidth(), stk.GetHeight())
				}
				if !bytes.Equal(stk.GetPngThumbnail(), pngThumb) {
					t.Errorf("PngThumbnail divergente")
				}
				if tc.replyTo == nil && stk.GetContextInfo() != nil {
					t.Errorf("esperava ContextInfo nil")
				}
				if tc.replyTo != nil {
					ci := stk.GetContextInfo()
					if ci == nil || ci.GetStanzaID() != tc.replyTo.ID || ci.GetParticipant() != tc.wantPartic {
						t.Errorf("ContextInfo inesperado: %+v", ci)
					}
				}
				assertMediaRoundTrip(t, waMsg, db.MediaTypeSticker, "image/webp", baseUpload.FileLength, "🏷️ [Figurinha]", 512, 512, 0, tc.isAnimated, pngThumb)
			})
		}
	})

	t.Run("VideoMessage normal e GIF", func(t *testing.T) {
		tests := []struct {
			name        string
			prepared    *media.PreparedMedia
			caption     string
			replyTo     *db.Message
			wantMime    string
			wantGif     bool
			wantText    string
			wantStanza  string
			wantPartic  string
			wantSeconds int
		}{
			{
				name: "vídeo normal com legenda, seconds e reply",
				prepared: &media.PreparedMedia{
					MediaType:     db.MediaTypeVideo,
					MimeType:      "video/webm",
					Data:          rawBytes,
					Width:         1280,
					Height:        720,
					Seconds:       18,
					IsAnimated:    false,
					JPEGThumbnail: jpegThumb,
				},
				caption: "clipe",
				replyTo: &db.Message{
					ID:        "VID_REPLY_1",
					SenderJID: memberJID.String(),
					Text:      "manda o vídeo",
				},
				wantMime:    "video/webm",
				wantGif:     false,
				wantText:    "🎥 clipe",
				wantStanza:  "VID_REPLY_1",
				wantPartic:  memberJID.ToNonAD().String(),
				wantSeconds: 18,
			},
			{
				name: "GIF com GifPlayback true e mime fallback",
				prepared: &media.PreparedMedia{
					MediaType:     db.MediaTypeVideo,
					Data:          rawBytes,
					Width:         480,
					Height:        270,
					Seconds:       4,
					IsAnimated:    true,
					JPEGThumbnail: jpegThumb,
				},
				caption:     "",
				wantMime:    "video/mp4",
				wantGif:     true,
				wantText:    "🎥 [Vídeo]",
				wantSeconds: 4,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				waMsg, err := BuildOutgoingMediaWhatsAppMessage(tc.prepared, baseUpload, tc.caption, groupJID, &myID, tc.replyTo)
				if err != nil {
					t.Fatalf("erro inesperado: %v", err)
				}
				vid := waMsg.GetVideoMessage()
				if vid == nil {
					t.Fatalf("esperava VideoMessage não-nulo")
				}
				if vid.GetMimetype() != tc.wantMime {
					t.Errorf("Mimetype = %q, want %q", vid.GetMimetype(), tc.wantMime)
				}
				if vid.GetGifPlayback() != tc.wantGif {
					t.Errorf("GifPlayback = %v, want %v", vid.GetGifPlayback(), tc.wantGif)
				}
				if tc.wantGif && vid.GifPlayback == nil {
					t.Errorf("esperava GifPlayback explicitamente setado")
				}
				if !tc.wantGif && vid.GifPlayback != nil {
					t.Errorf("esperava GifPlayback nil para vídeo normal")
				}
				if int(vid.GetSeconds()) != tc.wantSeconds {
					t.Errorf("Seconds = %d, want %d", vid.GetSeconds(), tc.wantSeconds)
				}
				if !bytes.Equal(vid.GetStreamingSidecar(), baseUpload.StreamingSidecar) {
					t.Errorf("StreamingSidecar divergente")
				}
				if !bytes.Equal(vid.GetJPEGThumbnail(), jpegThumb) {
					t.Errorf("JPEGThumbnail divergente")
				}
				if tc.caption == "" && vid.Caption != nil {
					t.Errorf("esperava Caption nil, got %q", vid.GetCaption())
				}
				if tc.caption != "" && vid.GetCaption() != tc.caption {
					t.Errorf("Caption = %q, want %q", vid.GetCaption(), tc.caption)
				}
				if tc.replyTo != nil {
					ci := vid.GetContextInfo()
					if ci == nil || ci.GetStanzaID() != tc.wantStanza || ci.GetParticipant() != tc.wantPartic {
						t.Errorf("ContextInfo inesperado: %+v", ci)
					}
				}
				assertMediaRoundTrip(t, waMsg, db.MediaTypeVideo, tc.wantMime, baseUpload.FileLength, tc.wantText, tc.prepared.Width, tc.prepared.Height, tc.wantSeconds, tc.wantGif, jpegThumb)
			})
		}
	})
}

func assertMediaRoundTrip(
	t *testing.T,
	waMsg *waE2E.Message,
	wantType string,
	wantMime string,
	wantLen uint64,
	wantText string,
	wantW, wantH, wantSeconds int,
	wantAnimated bool,
	wantThumb []byte,
) {
	t.Helper()

	if gotText := extractText(waMsg); gotText != wantText {
		t.Errorf("extractText() = %q, want %q", gotText, wantText)
	}

	msg := &db.Message{}
	populateMediaMetadata(msg, waMsg)

	if msg.MediaType != wantType {
		t.Errorf("MediaType = %q, want %q", msg.MediaType, wantType)
	}
	if msg.MediaMimeType != wantMime {
		t.Errorf("MediaMimeType = %q, want %q", msg.MediaMimeType, wantMime)
	}
	if msg.MediaFileLength != wantLen {
		t.Errorf("MediaFileLength = %d, want %d", msg.MediaFileLength, wantLen)
	}
	if msg.MediaWidth != wantW || msg.MediaHeight != wantH {
		t.Errorf("dimensões = %dx%d, want %dx%d", msg.MediaWidth, msg.MediaHeight, wantW, wantH)
	}
	if msg.MediaSeconds != wantSeconds {
		t.Errorf("MediaSeconds = %d, want %d", msg.MediaSeconds, wantSeconds)
	}
	if msg.MediaIsAnimated != wantAnimated {
		t.Errorf("MediaIsAnimated = %v, want %v", msg.MediaIsAnimated, wantAnimated)
	}
	if !bytes.Equal(msg.MediaThumbnail, wantThumb) {
		t.Errorf("MediaThumbnail divergente")
	}

	dl, err := BuildDownloadableMessage(msg)
	if err != nil {
		t.Fatalf("BuildDownloadableMessage() erro inesperado: %v", err)
	}
	switch wantType {
	case db.MediaTypeImage:
		img, ok := dl.(*waE2E.ImageMessage)
		if !ok {
			t.Fatalf("esperava *waE2E.ImageMessage, got %T", dl)
		}
		if img.GetDirectPath() != msg.MediaDirectPath || img.GetMimetype() != wantMime || img.GetFileLength() != wantLen || !bytes.Equal(img.GetMediaKey(), msg.MediaKey) {
			t.Errorf("ImageMessage downloadable divergente")
		}
	case db.MediaTypeSticker:
		stk, ok := dl.(*waE2E.StickerMessage)
		if !ok {
			t.Fatalf("esperava *waE2E.StickerMessage, got %T", dl)
		}
		if stk.GetDirectPath() != msg.MediaDirectPath || stk.GetMimetype() != wantMime || stk.GetFileLength() != wantLen || !bytes.Equal(stk.GetMediaKey(), msg.MediaKey) {
			t.Errorf("StickerMessage downloadable divergente")
		}
	case db.MediaTypeVideo:
		vid, ok := dl.(*waE2E.VideoMessage)
		if !ok {
			t.Fatalf("esperava *waE2E.VideoMessage, got %T", dl)
		}
		if vid.GetDirectPath() != msg.MediaDirectPath || vid.GetMimetype() != wantMime || vid.GetFileLength() != wantLen || !bytes.Equal(vid.GetMediaKey(), msg.MediaKey) {
			t.Errorf("VideoMessage downloadable divergente")
		}
	}
}
