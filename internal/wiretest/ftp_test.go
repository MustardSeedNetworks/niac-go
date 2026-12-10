//go:build (linux || darwin) && integration

package wiretest_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// D-NIAC-45: the campus pack's HP printer greets an FTP client with the
// banner HP documents for Jetdirect and takes its anonymous login, and curl,
// a real client, reads the greeting and the listing.
func TestPackPrinterGreetsFTP(t *testing.T) {
	authored, _ := startPack(t, "campus")
	var host string
	for index := range authored.Devices {
		if device := &authored.Devices[index]; device.Name == jetDirectPackPrinter && len(device.IPAddresses) > 0 {
			host = device.IPAddresses[0].String()
		}
	}
	if host == "" {
		t.Fatalf("the campus pack has no addressed %s", jetDirectPackPrinter)
	}

	conn := dialTCPRetrying(t, net.JoinHostPort(host, "21"))
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for _, exchange := range []struct{ command, want string }{
		{"", "220 JD FTP Server Ready\r\n"},
		{"USER anonymous\r\n", "331 User name okay, need password.\r\n"},
		{"PASS guest@\r\n", "230 User logged in, proceed.\r\n"},
		{"QUIT\r\n", "221 Goodbye.\r\n"},
	} {
		if exchange.command != "" {
			if _, err := conn.Write([]byte(exchange.command)); err != nil {
				t.Fatal(err)
			}
		}
		line, err := reader.ReadString('\n')
		if err != nil || line != exchange.want {
			t.Fatalf("%q answered %q (%v), want %q", strings.TrimSpace(exchange.command), line, err, exchange.want)
		}
	}

	curl, err := exec.LookPath("curl")
	if err != nil {
		t.Skip("curl is not installed")
	}
	output, err := exec.Command(curl, "-sv", "--max-time", "10", "ftp://"+host+"/").CombinedOutput()
	t.Logf("curl:\n%s", output)
	if err != nil || !strings.Contains(string(output), "< 220 JD FTP Server Ready") ||
		!strings.Contains(string(output), "10MB.bin") {
		t.Errorf("curl did not read the greeting and the listing: %v", err)
	}
}

const (
	ftpWireHost     = "10.254.200.8"
	ftpWireUser     = "tester"
	ftpWirePassword = "wire-only"
)

// #2693: the transfers a tester's FTP test makes, by curl in both modes and
// by a client written here, against an authored account.
func TestFTPTransfersOnTheWire(t *testing.T) {
	startAuthoredFile(t, "ftp-wire.yaml", "wiretest-ftp")
	dialTCPRetrying(t, net.JoinHostPort(ftpWireHost, "21")).Close()
	curl, lookErr := exec.LookPath("curl")
	if lookErr != nil {
		t.Fatal("curl is not installed")
	}
	account := ftpWireUser + ":" + ftpWirePassword
	base := "ftp://" + ftpWireHost + "/"
	run := func(args ...string) (string, error) {
		output, err := exec.Command(curl, append([]string{"-sS", "--max-time", "60"}, args...)...).CombinedOutput()
		return string(output), err
	}

	t.Run("wrong password", func(t *testing.T) {
		output, err := run("-u", ftpWireUser+":guess", base)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != curlLoginDenied {
			t.Errorf("curl with a wrong password: %v\n%s", err, output)
		}
	})
	t.Run("anonymous refused", func(t *testing.T) {
		if output, err := run(base); err == nil {
			t.Errorf("an anonymous login was accepted:\n%s", output)
		}
	})
	t.Run("passive listing", func(t *testing.T) {
		output, err := run("-u", account, "--list-only", base)
		if err != nil || strings.Join(strings.Fields(output), " ") != "1MB.bin 10MB.bin 100MB.bin" {
			t.Errorf("NLST: %v\n%q", err, output)
		}
	})
	ftpWireCurlTransfers(t, run, account, base)
	t.Run("raw client", func(t *testing.T) {
		if got := ftpRawRetrieve(t, ftpWireHost, "500KB"); got != 500<<10 {
			t.Errorf("RETR 500KB read %d bytes", got)
		}
	})
}

// ftpWireCurlTransfers downloads in both modes and uploads with curl.
func ftpWireCurlTransfers(t *testing.T, run func(...string) (string, error), account, base string) {
	t.Helper()
	for _, mode := range []struct {
		name  string
		flags []string
	}{{"passive", []string{"--ftp-pasv"}}, {"active", []string{"--ftp-port", "-"}}} {
		t.Run(mode.name+" download", func(t *testing.T) {
			args := append([]string{"-u", account}, mode.flags...)
			output, err := run(append(args, "-o", os.DevNull,
				"-w", "%{size_download} %{speed_download}", base+"10MB.bin")...)
			size, speed, _ := strings.Cut(output, " ")
			t.Logf("%s download: %s bytes/s", mode.name, speed)
			if err != nil || size != strconv.Itoa(10<<20) {
				t.Errorf("RETR 10MB.bin: %v, downloaded %q", err, output)
			}
		})
	}
	t.Run("upload", func(t *testing.T) {
		upload := filepath.Join(t.TempDir(), "results.bin")
		if err := os.WriteFile(upload, bytes.Repeat([]byte("niac"), 3<<18), 0o600); err != nil {
			t.Fatal(err)
		}
		output, err := run("-u", account, "-T", upload, "-w", "%{size_upload} %{speed_upload}", base)
		size, speed, _ := strings.Cut(output, " ")
		t.Logf("upload: %s bytes/s", speed)
		if err != nil || size != strconv.Itoa(3<<20) {
			t.Errorf("STOR: %v, uploaded %q", err, output)
		}
	})
}

// curlLoginDenied is curl's exit code for a refused login.
const curlLoginDenied = 67

// ftpRawRetrieve logs in, opens an EPSV data connection before RETR, as
// many clients do, and returns how many bytes the file was.
func ftpRawRetrieve(t *testing.T, host, name string) int64 {
	t.Helper()
	conn := dialTCPRetrying(t, net.JoinHostPort(host, "21"))
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	reader := bufio.NewReader(conn)
	exchange := func(command, want string) string {
		if command != "" {
			if _, err := conn.Write([]byte(command + "\r\n")); err != nil {
				t.Fatal(err)
			}
		}
		line, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, want) {
			t.Fatalf("%q answered %q (%v), want %s", command, line, err, want)
		}
		return line
	}
	exchange("", "220")
	exchange("USER "+ftpWireUser, "331")
	exchange("PASS "+ftpWirePassword, "230")
	exchange("TYPE I", "200")
	epsv := exchange("EPSV", "229")
	_, port, _ := strings.Cut(strings.TrimSuffix(strings.TrimSpace(epsv), "|)."), "(|||")
	data, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 10*time.Second)
	if err != nil {
		t.Fatalf("data connection to %s: %v", port, err)
	}
	defer data.Close()
	exchange("RETR "+name, "150")
	_ = data.SetDeadline(time.Now().Add(time.Minute))
	read, err := io.Copy(io.Discard, data)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	exchange("", "226")
	exchange("QUIT", "221")

	return read
}
