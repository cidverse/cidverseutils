package redact

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPhraseAddition(t *testing.T) {
	globalRedactor.Reset()

	// protect phrase
	ProtectPhrase("bXlzZWNyZXQ=")
	assert.Equal(t, 5, globalRedactor.ProtectedPhraseCount()) // input, base64 decoded, base64 encoded, hex lower / upper
	//assert.Equal(t, "bXlzZWNyZXQ=", protectedPhrases[0])
	//assert.Equal(t, "mysecret", protectedPhrases[1])
	//assert.Equal(t, "YlhselpXTnlaWFE9", protectedPhrases[2])
}

func TestRedaction(t *testing.T) {
	globalRedactor.Reset()

	// protect phrase
	ProtectPhrase("mysecret")

	// check redacted
	out := Redact("abc mysecret def")
	assert.Equal(t, "abc [MASKED] def", out)
}

func TestRedactionBase64(t *testing.T) {
	globalRedactor.Reset()

	// protect phrase
	ProtectPhrase("mysecret")

	// check redacted
	out := Redact("abc bXlzZWNyZXQ= def")
	assert.Equal(t, "abc [MASKED] def", out)
}

func TestRedactionBase64Encoded(t *testing.T) {
	globalRedactor.Reset()

	// protect phrase
	ProtectPhrase("bXlzZWNyZXQ=")

	// check redacted
	out := Redact("test mysecret test")
	assert.Equal(t, "test [MASKED] test", out)
}

func TestProtectPhraseHex(t *testing.T) {
	r := NewRedactor(nil)
	r.ProtectPhrase("hunter2")

	assert.Equal(t, "x [MASKED]0a", r.Redact("x 68756e74657232"+"0a"))
	assert.Equal(t, "x [MASKED]", r.Redact("x 68756E74657232"))
}

func TestRedactorConcurrent(t *testing.T) {
	r := NewRedactor(nil)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		i := i
		wg.Add(2)
		go func() {
			defer wg.Done()
			r.ProtectPhrase(fmt.Sprintf("secret-%d", i))
		}()
		go func() {
			defer wg.Done()
			_ = r.Redact("log line with secret-1")
		}()
	}
	wg.Wait()

	assert.Equal(t, "[MASKED]", r.Redact("secret-19"))
}
