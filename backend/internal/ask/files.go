package ask

import (
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// File answers (D-40): sniffed, size-limited and stored in PostgreSQL. The
// type is decided from the bytes, not from what the browser claims.

var (
	imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}
	docExt     = map[string]bool{".docx": true, ".xlsx": true, ".pptx": true, ".odt": true, ".ods": true, ".odp": true}
	// Browsers record audio as WebM/Ogg (Chrome, Firefox) or MP4 (Safari);
	// content sniffing reports WebM and MP4 as video even for audio only.
	audioTypes = map[string]bool{"video/webm": true, "audio/webm": true, "application/ogg": true, "audio/ogg": true, "video/mp4": true, "audio/mp4": true, "audio/mpeg": true, "audio/wave": true}
	videoTypes = map[string]bool{"video/webm": true, "video/mp4": true}
)

func baseType(ct string) string {
	t, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	}
	return t
}

// AllowedFile decides whether sniffed content of name is acceptable for q
// and returns the content type to store.
func AllowedFile(q Question, name, sniffed, claimed string) (string, bool) {
	sniffed, claimed = baseType(sniffed), baseType(claimed)
	switch q.Type {
	case Audio:
		if audioTypes[sniffed] {
			// Keep the browser's audio/* label for playback when the bytes agree.
			if strings.HasPrefix(claimed, "audio/") && audioTypes[claimed] {
				return claimed, true
			}
			return sniffed, true
		}
		return "", false
	case Video:
		return sniffed, videoTypes[sniffed]
	case File:
		ext := strings.ToLower(path.Ext(name))
		for _, a := range q.Body.Accept {
			switch {
			case (a == "image" || a == "any") && imageTypes[sniffed]:
				return sniffed, true
			case (a == "pdf" || a == "document" || a == "any") && sniffed == "application/pdf":
				return sniffed, true
			case (a == "document" || a == "any") && sniffed == "text/plain":
				return "text/plain; charset=utf-8", true
			case (a == "document" || a == "any") && sniffed == "application/zip" && docExt[ext]:
				return mime.TypeByExtension(ext), true
			}
		}
	}
	return "", false
}

// MaxBytes is the largest file a question takes.
func MaxBytes(q Question) int64 {
	switch q.Type {
	case Audio:
		return AudioMaxBytes
	case Video:
		return VideoMaxBytes
	}
	return int64(q.Body.MaxMB) << 20
}

// CleanName makes an uploaded file's name safe to store and send back.
func CleanName(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == '"' || r == 127 {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		name = "answer"
	}
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:120])
	}
	return name
}

// InlineSafe types can be shown in the page (players, images); everything
// else downloads.
func InlineSafe(ct string) bool {
	t := baseType(ct)
	return imageTypes[t] || strings.HasPrefix(t, "audio/") || strings.HasPrefix(t, "video/") || t == "application/ogg"
}

// StoredFile is an uploaded file with its bytes.
type StoredFile struct {
	Name        string
	ContentType string
	Data        []byte
}

// Serve sends the file: images, sound and video play in the page, the rest
// downloads.
func (f StoredFile) Serve(w http.ResponseWriter) error {
	disp := "attachment"
	if InlineSafe(f.ContentType) {
		disp = "inline"
	}
	h := w.Header()
	h.Set("Content-Type", f.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(f.Data)))
	h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": f.Name}))
	// Uploaded bytes never run as a page, even if a browser were to sniff them.
	h.Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; img-src 'self'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	_, err := w.Write(f.Data)
	return err
}
