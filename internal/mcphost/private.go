// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

func privateDir(path string) error {
	if err := rejectLinks(path); err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	if err := restrictDirectory(path); err != nil {
		return err
	}
	return checkPrivate(path, true)
}

func rejectLinks(path string) error {
	for p := path; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil && !os.IsNotExist(err) {
			return failure("relay_configuration_error")
		}
		if err == nil && linkedFile(info) {
			return failure("relay_configuration_error")
		}
		if filepath.Dir(p) == p {
			return nil
		}
	}
}

func checkPrivate(path string, directory bool) error {
	i, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if linkedFile(i) || i.IsDir() != directory || (!directory && !i.Mode().IsRegular()) || !ownedPrivate(i) {
		return failure("relay_configuration_error")
	}
	return privatePathOwner(path)
}

func readPrivate(path string) ([]byte, error) {
	if err := checkPrivate(path, false); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) {
		return nil, failure("relay_configuration_error")
	}
	if after.Size() > 64*1024*1024 {
		return nil, failure("relay_frame_too_large")
	}
	return io.ReadAll(f)
}

func atomicPrivate(path string, data []byte) error {
	if _, err := os.Lstat(path); err == nil {
		if err := checkPrivate(path, false); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".private-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func loadKey(parent context.Context, directory string) ([]byte, error) {
	if err := privateDir(directory); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(directory, ".key.lock")
	if _, err := os.Lstat(lockPath); err == nil {
		if err := checkPrivate(lockPath, false); err != nil {
			return nil, err
		}
	}
	lock := flock.New(lockPath, flock.SetPermissions(0o600))
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	locked, err := lock.TryLockContext(ctx, 50*time.Millisecond)
	if err != nil || !locked {
		return nil, failure("relay_busy")
	}
	defer func() { _ = lock.Unlock() }()
	data, err := loadKeyData(directory)
	if err != nil {
		return nil, err
	}
	data, err = unprotectKey(data)
	if err != nil {
		return nil, err
	}
	key, err := base64.URLEncoding.Strict().DecodeString(string(data))
	if err != nil || len(key) != 32 {
		return nil, failure("relay_store_corrupt")
	}
	return key, nil
}

func loadKeyData(directory string) ([]byte, error) {
	path := filepath.Join(directory, "key")
	data, err := readPrivate(path)
	if os.IsNotExist(err) {
		key := make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		data, err = protectKey([]byte(base64.URLEncoding.EncodeToString(key)))
		if err != nil {
			return nil, err
		}
		if err = atomicPrivate(path, data); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return data, nil
}

// Fernet is retained for compatibility with encrypted Python host ledgers.
func seal(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[16:])
	if err != nil {
		return nil, err
	}
	padding := aes.BlockSize - len(data)%aes.BlockSize
	padded := append([]byte(nil), data...)
	for range padding {
		padded = append(padded, byte(padding))
	}
	token := make([]byte, 25+len(padded))
	token[0] = 0x80
	binary.BigEndian.PutUint64(token[1:9], uint64(time.Now().Unix()))
	if _, err = rand.Read(token[9:25]); err != nil {
		return nil, err
	}
	cipher.NewCBCEncrypter(block, token[9:25]).CryptBlocks(token[25:], padded)
	mac := hmac.New(sha256.New, key[:16])
	mac.Write(token)
	token = append(token, mac.Sum(nil)...)
	return []byte(base64.URLEncoding.EncodeToString(token)), nil
}

func unseal(key, encoded []byte) ([]byte, error) {
	token, err := base64.URLEncoding.Strict().DecodeString(string(encoded))
	if err != nil || len(token) < 73 || token[0] != 0x80 || (len(token)-57)%16 != 0 {
		return nil, failure("relay_store_corrupt")
	}
	n := len(token) - 32
	mac := hmac.New(sha256.New, key[:16])
	mac.Write(token[:n])
	if !hmac.Equal(token[n:], mac.Sum(nil)) {
		return nil, failure("relay_store_corrupt")
	}
	block, err := aes.NewCipher(key[16:])
	if err != nil {
		return nil, err
	}
	plain := make([]byte, n-25)
	cipher.NewCBCDecrypter(block, token[9:25]).CryptBlocks(plain, token[25:n])
	padding := int(plain[len(plain)-1])
	if padding < 1 || padding > 16 {
		return nil, failure("relay_store_corrupt")
	}
	for _, b := range plain[len(plain)-padding:] {
		if int(b) != padding {
			return nil, failure("relay_store_corrupt")
		}
	}
	return plain[:len(plain)-padding], nil
}

func registryDirectory(registry string) (string, error) {
	if registry == "" {
		return "", errors.New("MCP requires an explicit registry")
	}
	p, err := filepath.Abs(filepath.Dir(registry))
	if err != nil {
		return "", err
	}
	return p, rejectLinks(p)
}
