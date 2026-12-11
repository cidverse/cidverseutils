package redact

import (
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
)

var globalRedactor = NewRedactor(nil)
var MASKED = "[MASKED]"

type Redactor struct {
	mu        sync.RWMutex
	phrases   []string
	maskValue string
}

func (r *Redactor) ProtectPhrase(phrase string) {
	if phrase == "" {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if slices.Contains(r.phrases, phrase) {
		return
	}
	r.phrases = append(r.phrases, phrase)

	// add base64 decoded version, if the phrase is base64 encoded
	if isBase64(phrase) {
		decodedValue, _ := base64.StdEncoding.DecodeString(phrase)
		r.phrases = append(r.phrases, string(decodedValue))
	}

	// add base64 and hex (lower / upper case) encoded versions of the phrase
	r.phrases = append(r.phrases, base64.StdEncoding.EncodeToString([]byte(phrase)))
	phraseHex := hex.EncodeToString([]byte(phrase))
	r.phrases = append(r.phrases, phraseHex)
	if upper := strings.ToUpper(phraseHex); upper != phraseHex {
		r.phrases = append(r.phrases, upper)
	}

	// longest first, so a phrase that contains another one is masked as a whole
	slices.SortStableFunc(r.phrases, func(a, b string) int { return len(b) - len(a) })
}

func (r *Redactor) Redact(input string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, phrase := range r.phrases {
		input = strings.ReplaceAll(input, phrase, r.maskValue)
	}

	return input
}

func (r *Redactor) ProtectedPhraseCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.phrases)
}

func (r *Redactor) SetMaskValue(maskValue string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.maskValue = maskValue
}

func (r *Redactor) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.phrases = nil
	r.maskValue = MASKED
}

func NewRedactor(phrases []string) *Redactor {
	return &Redactor{phrases: phrases, maskValue: MASKED}
}

// ProtectPhrase will cause the provided phrase to be redacted (also base64 / hex encoded values)
func ProtectPhrase(phrase string) {
	globalRedactor.ProtectPhrase(phrase)
}

// Redact redacts all protected phrases in the input string
func Redact(input string) string {
	return globalRedactor.Redact(input)
}
