// SPDX-License-Identifier: AGPL-3.0-or-later

package msgconv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

var fakeVideo = []byte("not really a video")

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// newFakeMediaClient returns a client that gets the given HTTP status and fakeVideo for every download.
func newFakeMediaClient(t *testing.T, status int) *whatsmeow.Client {
	t.Helper()
	cli := whatsmeow.NewClient(&store.Device{}, nil)
	cli.SetMediaHTTPClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(fakeVideo)), Header: http.Header{}}, nil
	})})
	// The media host list normally comes from the WhatsApp socket and there's no public way to set it.
	field := reflect.ValueOf(cli).Elem().FieldByName("mediaConnCache")
	if !field.IsValid() {
		t.Fatal("whatsmeow.Client.mediaConnCache was renamed, update this test")
	}
	*(**whatsmeow.MediaConn)(unsafe.Pointer(field.UnsafeAddr())) = &whatsmeow.MediaConn{
		TTL: 3600, FetchedAt: time.Now(), Hosts: []whatsmeow.MediaConnHost{{Hostname: "media.invalid"}},
	}
	return cli
}

type upload struct {
	data     []byte
	mimeType string
}

type fakeIntent struct {
	bridgev2.MatrixAPI
	uploads       []upload
	failThumbnail bool
}

func (fi *fakeIntent) UploadMedia(_ context.Context, _ id.RoomID, data []byte, fileName, mimeType string) (id.ContentURIString, *event.EncryptedFileInfo, error) {
	fi.uploads = append(fi.uploads, upload{bytes.Clone(data), mimeType})
	clear(data) // the real method encrypts in place
	if strings.HasPrefix(fileName, "thumbnail") {
		if fi.failThumbnail {
			return "", &event.EncryptedFileInfo{}, errors.New("upload failed")
		}
		return "mxc://example/thumb", nil, nil
	}
	return "mxc://example/media", nil, nil
}

func (fi *fakeIntent) UploadMediaStream(_ context.Context, _ id.RoomID, _ int64, _ bool, cb bridgev2.FileStreamCallback) (id.ContentURIString, *event.EncryptedFileInfo, error) {
	file, err := os.CreateTemp("", "wa-video-thumbnail-test-*")
	if err != nil {
		return "", nil, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err = cb(file); err != nil {
		return "", nil, err
	}
	fi.uploads = append(fi.uploads, upload{nil, "stream"})
	return "mxc://example/media", nil, nil
}

func makeJPEG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 72)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeVideo(thumbnail []byte) *waE2E.VideoMessage {
	hash := sha256.Sum256(fakeVideo)
	return &waE2E.VideoMessage{
		DirectPath: proto.String("/video?x=1"), Mimetype: proto.String("video/mp4"), FileSHA256: hash[:],
		FileLength: proto.Uint64(uint64(len(fakeVideo))), Width: proto.Uint32(400), Height: proto.Uint32(720),
		JPEGThumbnail: thumbnail,
	}
}

func convertWith(cli *whatsmeow.Client, intent *fakeIntent, msg MediaMessage, isViewOnce bool) *bridgev2.ConvertedMessagePart {
	ctx := context.WithValue(context.Background(), contextKeyClient, cli)
	ctx = context.WithValue(ctx, contextKeyIntent, bridgev2.MatrixAPI(intent))
	ctx = context.WithValue(ctx, contextKeyPortal, &bridgev2.Portal{Portal: &database.Portal{MXID: "!room:example"}})
	part, _ := (&MessageConverter{}).convertMediaMessage(ctx, msg, "video attachment", &types.MessageInfo{}, isViewOnce, nil)
	return part
}

func assertNoThumbnail(t *testing.T, part *bridgev2.ConvertedMessagePart) {
	t.Helper()
	if part.Content.URL != "mxc://example/media" {
		t.Fatalf("media was not bridged: %+v", part.Content)
	}
	if info := part.Content.Info; info.ThumbnailURL != "" || info.ThumbnailFile != nil || info.ThumbnailInfo != nil {
		t.Fatalf("unexpected thumbnail: %+v", info)
	}
}

func TestVideoThumbnail(t *testing.T) {
	thumbnail := makeJPEG(t)
	large := makeVideo(bytes.Clone(thumbnail))
	large.FileLength = proto.Uint64(uploadFileThreshold + 1)
	for name, msg := range map[string]*waE2E.VideoMessage{"in memory": makeVideo(bytes.Clone(thumbnail)), "streamed": large} {
		t.Run(name, func(t *testing.T) {
			intent := &fakeIntent{}
			part := convertWith(newFakeMediaClient(t, 200), intent, msg, false)
			info := part.Content.Info
			if part.Content.URL != "mxc://example/media" || info.ThumbnailURL != "mxc://example/thumb" || info.ThumbnailInfo == nil {
				t.Fatalf("missing media or thumbnail: %+v %+v", part.Content, info)
			}
			if ti := info.ThumbnailInfo; ti.MimeType != "image/jpeg" || ti.Size != len(thumbnail) || ti.Width != 40 || ti.Height != 72 {
				t.Fatalf("wrong thumbnail info: %+v", ti)
			}
			if info.Width != 400 || info.Height != 720 || info.MimeType != "video/mp4" {
				t.Fatalf("video info changed: %+v", info)
			}
			if len(intent.uploads) != 2 || !bytes.Equal(intent.uploads[1].data, thumbnail) || intent.uploads[1].mimeType != "image/jpeg" {
				t.Fatalf("wrong uploads: %d", len(intent.uploads))
			}
			if !bytes.Equal(msg.JPEGThumbnail, thumbnail) {
				t.Fatal("upload modified the source message")
			}
		})
	}
}

func TestVideoThumbnailSkipped(t *testing.T) {
	thumbnail := makeJPEG(t)
	flagged := makeVideo(thumbnail)
	flagged.ViewOnce = proto.Bool(true)
	video := makeVideo(nil)
	photo := &waE2E.ImageMessage{
		DirectPath: video.DirectPath, Mimetype: proto.String("image/jpeg"), FileSHA256: video.FileSHA256,
		FileLength: video.FileLength, JPEGThumbnail: thumbnail,
	}
	for name, test := range map[string]struct {
		msg      MediaMessage
		viewOnce bool
	}{
		"view-once wrapper":   {makeVideo(thumbnail), true},
		"view-once flag":      {flagged, false},
		"image":               {photo, false},
		"no thumbnail":        {makeVideo(nil), false},
		"not a JPEG":          {makeVideo([]byte("garbage")), false},
		"truncated JPEG":      {makeVideo(thumbnail[:20]), false},
		"oversized thumbnail": {makeVideo(append(bytes.Clone(thumbnail), make([]byte, maxEmbeddedThumbnailSize)...)), false},
	} {
		t.Run(name, func(t *testing.T) {
			intent := &fakeIntent{}
			assertNoThumbnail(t, convertWith(newFakeMediaClient(t, 200), intent, test.msg, test.viewOnce))
			if len(intent.uploads) != 1 {
				t.Fatalf("expected only the media upload, got %d", len(intent.uploads))
			}
		})
	}
}

func TestVideoThumbnailUploadFailure(t *testing.T) {
	intent := &fakeIntent{failThumbnail: true}
	assertNoThumbnail(t, convertWith(newFakeMediaClient(t, 200), intent, makeVideo(makeJPEG(t)), false))
	if len(intent.uploads) != 2 {
		t.Fatalf("expected a thumbnail upload attempt, got %d uploads", len(intent.uploads))
	}
}

func TestVideoMediaRetry(t *testing.T) {
	intent := &fakeIntent{}
	part := convertWith(newFakeMediaClient(t, 404), intent, makeVideo(makeJPEG(t)), false)
	failed, ok := part.Extra[FailedMediaField].(*PreparedMedia)
	if !ok || len(intent.uploads) != 0 {
		t.Fatalf("expected a failed media notice without uploads: %+v", part)
	}
	serialized, err := json.Marshal(failed)
	if err != nil {
		t.Fatal(err)
	} else if bytes.Contains(bytes.ToLower(serialized), []byte("thumbnail")) {
		t.Fatalf("thumbnail leaked into failed media metadata: %s", serialized)
	}
	var restored PreparedMedia
	if err = json.Unmarshal(serialized, &restored); err != nil {
		t.Fatal(err)
	}
	restored.FailedKeys.DirectPath = "/new-path?x=1"
	edit := (&MessageConverter{}).MediaRetryToMatrix(
		context.Background(), &restored, newFakeMediaClient(t, 200), intent,
		&bridgev2.Portal{Portal: &database.Portal{MXID: "!room:example"}}, &database.Message{},
	)
	content := edit.ModifiedParts[0].Content
	if content.URL != "mxc://example/media" || content.MsgType != event.MsgVideo || content.Info.ThumbnailInfo != nil {
		t.Fatalf("media retry failed: %+v", content)
	}
}
