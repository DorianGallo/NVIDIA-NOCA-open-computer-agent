package state

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

func hex4() string {
	out := make([]byte, 2)
	if _, err := rand.Read(out); err != nil {
		panic(fmt.Sprintf("crypto random id: %v", err))
	}
	return hex.EncodeToString(out)
}
