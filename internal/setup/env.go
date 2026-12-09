package setup

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/docs"
)

// ConfigEnvFile is Dogumentor's optional settings file: $DGM_ENV_FILE when set
// (a ~ prefix is expanded), otherwise $XDG_CONFIG_HOME/dogumentor/.env, by default
// ~/.config/dogumentor/.env. Variables already set in the environment win over the
// file. DGM_ENV_FILE itself has to come from the environment, not a file.
func ConfigEnvFile() string {
	if p := os.Getenv("DGM_ENV_FILE"); p != "" {
		if abs, err := docs.ExpandPath(p); err == nil {
			return abs
		}
		return p
	}
	base := configBase()
	if base == "" {
		return ""
	}
	return filepath.Join(base, "dogumentor", ".env")
}

// ConfigDir is Dogumentor's settings folder, by default ~/.config/dogumentor.
func ConfigDir() string {
	base := configBase()
	if base == "" {
		return ""
	}
	return filepath.Join(base, "dogumentor")
}

// configBase is $XDG_CONFIG_HOME, by default ~/.config.
func configBase() string {
	if base := os.Getenv("XDG_CONFIG_HOME"); base != "" {
		return base
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config")
}

// EnvFileExplicit reports whether the settings file was chosen with
// DGM_ENV_FILE. An explicitly chosen file must exist.
func EnvFileExplicit() bool { return os.Getenv("DGM_ENV_FILE") != "" }

// LoadEnvFile reads KEY=VALUE lines into the environment. Blank lines,
// # comments and an optional "export " prefix are allowed; values may be
// wrapped in single or double quotes.
//
// If the file doesn't exist, what happens depends on where the path came from:
//   - ~/.config/dogumentor/.env (the default): fine, Dogumentor runs without settings.
//   - a path set with DGM_ENV_FILE: an error, because the user asked for
//     that file and probably mistyped the path.
func LoadEnvFile(path string) error {
	values, _, err := parseEnvFile(path)
	if os.IsNotExist(err) && !EnvFileExplicit() {
		return nil
	}
	if err != nil {
		return err
	}
	for key, value := range values {
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, value)
		}
	}
	return nil
}

// parseEnvFile reads a .env file without touching the environment. It returns
// the values and the keys in file order.
func parseEnvFile(path string) (map[string]string, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	values := map[string]string{}
	var keys []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		} else if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		if key == "" {
			continue
		}
		if _, seen := values[key]; !seen {
			keys = append(keys, key)
		}
		values[key] = value
	}
	return values, keys, sc.Err()
}
