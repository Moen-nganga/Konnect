package client

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const credentialsFile = "credentials.json"

var ErrNoCredentials = errors.New("client: no saved credentials")

func LoadCredentials(dir string) (Credentials, error) {
	data, err := os.ReadFile(filepath.Join(dir, credentialsFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Credentials{}, ErrNoCredentials
		}
		return Credentials{}, err
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return Credentials{}, err
	}
	if creds.Server == "" || creds.Token == "" {
		return Credentials{}, ErrNoCredentials
	}
	return creds, nil
}

func SaveCredentials(dir string, creds Credentials) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, credentialsFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func ClearCredentials(dir string) error {
	err := os.Remove(filepath.Join(dir, credentialsFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

const serverFile = "server.txt"

func LoadServer(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, serverFile))
	if err != nil {
		return DefaultServer
	}
	server := strings.TrimSpace(string(data))
	if server == "" {
		return DefaultServer
	}
	return server
}

func SaveServer(dir, server string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, serverFile), []byte(server), 0o600)
}

func ClearServer(dir string) error {
	err := os.Remove(filepath.Join(dir, serverFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func ValidateServer(server string) error {
	_, _, err := endpoints(server)
	return err
}