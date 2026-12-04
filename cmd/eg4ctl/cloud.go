// cloud subcommands — monitor.eg4electronics.com (WManage) fallback path.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"

	"github.com/chrisbergeron/eg4ctl/internal/cloud"
)

func cloudUsage() {
	fmt.Fprint(os.Stderr, `eg4ctl cloud — EG4 monitor portal client (read-only)

Usage: eg4ctl cloud <subcommand> [flags]

Subcommands:
  devices    List inverters/midboxes on the account
  runtime    Live electrical snapshot (--serial)
  energy     Daily/lifetime energy counters (--serial)
  gridboss   GridBoss/midbox live snapshot (--serial)
  mode       Working-mode FUNC_* flags from hold register 21 (--serial)
  read-hold  Raw remote hold-register read (--serial --reg --count)

Credentials: EG4_CLOUD_ACCOUNT + EG4_CLOUD_PASSWORD, or --creds-from-bao to
read secret/holdingco/cb/cb/eg4 via the bao CLI. Nothing is written to disk.
Serial defaults: EG4_CLOUD_SERIAL. Base URL override: EG4_CLOUD_BASE.
`)
	os.Exit(2)
}

func cmdCloud(args []string) error {
	if len(args) < 1 {
		cloudUsage()
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "devices":
		return cloudDevices(rest)
	case "runtime":
		return cloudRuntime(rest)
	case "energy":
		return cloudEnergy(rest)
	case "gridboss":
		return cloudGridboss(rest)
	case "mode":
		return cloudMode(rest)
	case "read-hold":
		return cloudReadHold(rest)
	default:
		cloudUsage()
	}
	return nil
}

// cloudFlags registers the shared flags and returns a getter that builds the
// client after fs.Parse.
func cloudFlags(fs *flag.FlagSet) func() (*cloud.Client, error) {
	account := fs.String("account", os.Getenv("EG4_CLOUD_ACCOUNT"), "portal account")
	password := fs.String("password", "", "portal password (prefer EG4_CLOUD_PASSWORD)")
	fromBao := fs.Bool("creds-from-bao", false, "read creds from bao secret/holdingco/cb/cb/eg4")
	base := fs.String("base", envDefault("EG4_CLOUD_BASE", cloud.DefaultBaseURL), "portal base URL")
	return func() (*cloud.Client, error) {
		acct, pass := *account, *password
		if pass == "" {
			pass = os.Getenv("EG4_CLOUD_PASSWORD")
		}
		if (acct == "" || pass == "") && *fromBao {
			var err error
			acct, pass, err = credsFromBao()
			if err != nil {
				return nil, err
			}
		}
		if acct == "" || pass == "" {
			return nil, fmt.Errorf("need EG4_CLOUD_ACCOUNT + EG4_CLOUD_PASSWORD (or --creds-from-bao)")
		}
		return &cloud.Client{BaseURL: *base, Account: acct, Password: pass}, nil
	}
}

// credsFromBao shells out to the bao CLI so the secret never lands on disk
// and this binary needs no vault SDK.
func credsFromBao() (account, password string, err error) {
	out, err := exec.Command("bao", "kv", "get", "-format=json", "secret/holdingco/cb/cb/eg4").Output()
	if err != nil {
		return "", "", fmt.Errorf("bao kv get: %w (is the vault unsealed and VAULT_ADDR set?)", err)
	}
	var doc struct {
		Data struct {
			Data struct {
				Username string `json:"username"`
				Password string `json:"password"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return "", "", fmt.Errorf("bao kv get: bad JSON: %w", err)
	}
	if doc.Data.Data.Username == "" || doc.Data.Data.Password == "" {
		return "", "", fmt.Errorf("bao secret missing username/password keys")
	}
	return doc.Data.Data.Username, doc.Data.Data.Password, nil
}

func serialFlag(fs *flag.FlagSet) *string {
	return fs.String("serial", os.Getenv("EG4_CLOUD_SERIAL"), "device serial number")
}

func requireSerial(serial string) error {
	if serial == "" {
		return fmt.Errorf("--serial (or EG4_CLOUD_SERIAL) is required; see: eg4ctl cloud devices")
	}
	return nil
}

func emitJSON(raw json.RawMessage) error {
	_, err := os.Stdout.Write(append(raw, '\n'))
	return err
}

func cloudDevices(args []string) error {
	fs := flag.NewFlagSet("cloud devices", flag.ExitOnError)
	format := fs.String("format", "text", "output: text|json")
	mk := cloudFlags(fs)
	fs.Parse(args)
	c, err := mk()
	if err != nil {
		return err
	}
	devs, err := c.ListDevices(context.Background())
	if err != nil {
		return err
	}
	if *format == "json" {
		return json.NewEncoder(os.Stdout).Encode(devs)
	}
	for _, d := range devs {
		mark := " "
		if d.Lost {
			mark = "!"
		}
		fmt.Printf("%s %-10s  %-11s  datalog=%s  plant=%s  %s  (last: %s)\n",
			mark, d.SerialNum, d.DeviceTypeText, d.DatalogSn, d.PlantName, d.StatusText, d.LastUpdateTime)
	}
	return nil
}

func cloudRuntime(args []string) error {
	fs := flag.NewFlagSet("cloud runtime", flag.ExitOnError)
	format := fs.String("format", "text", "output: text|json")
	serial := serialFlag(fs)
	mk := cloudFlags(fs)
	fs.Parse(args)
	if err := requireSerial(*serial); err != nil {
		return err
	}
	c, err := mk()
	if err != nil {
		return err
	}
	rt, err := c.InverterRuntime(context.Background(), *serial)
	if err != nil {
		return err
	}
	if *format == "json" {
		return emitJSON(rt.Raw)
	}
	fmt.Printf("inverter %s  %s  (device time %s)\n", rt.SerialNum, rt.StatusText, rt.DeviceTime)
	fmt.Printf("  soc        %d%%  vbat %.1f V\n", rt.SOC, float64(rt.VBat)/10)
	fmt.Printf("  pv         %.1f/%.1f/%.1f V  %d/%d/%d W  (total %d W)\n",
		float64(rt.Vpv1)/10, float64(rt.Vpv2)/10, float64(rt.Vpv3)/10,
		rt.Ppv1, rt.Ppv2, rt.Ppv3, rt.Ppv1+rt.Ppv2+rt.Ppv3)
	fmt.Printf("  battery    charge %d W  discharge %d W\n", rt.PCharge, rt.PDisCharge)
	fmt.Printf("  grid       import %d W  export %d W   eps %d W\n", rt.PToUser, rt.PToGrid, rt.PEps)
	if rt.FaultCode != 0 || rt.WarnCode != 0 {
		fmt.Printf("  ATTENTION  fault=%d warning=%d\n", rt.FaultCode, rt.WarnCode)
	}
	return nil
}

func cloudEnergy(args []string) error {
	fs := flag.NewFlagSet("cloud energy", flag.ExitOnError)
	format := fs.String("format", "text", "output: text|json")
	serial := serialFlag(fs)
	mk := cloudFlags(fs)
	fs.Parse(args)
	if err := requireSerial(*serial); err != nil {
		return err
	}
	c, err := mk()
	if err != nil {
		return err
	}
	e, err := c.InverterEnergy(context.Background(), *serial)
	if err != nil {
		return err
	}
	if *format == "json" {
		return emitJSON(e.Raw)
	}
	fmt.Printf("inverter %s  soc %d%%  (kWh today / lifetime)\n", e.SerialNum, e.SOC)
	fmt.Printf("  yield      %s / %s\n", e.TodayYieldingText, e.TotalYieldingText)
	fmt.Printf("  charge     %s / %s\n", e.TodayChargingText, e.TotalChargingText)
	fmt.Printf("  discharge  %s / %s\n", e.TodayDischargingText, e.TotalDischargingText)
	fmt.Printf("  import     %s / %s\n", e.TodayImportText, e.TotalImportText)
	fmt.Printf("  export     %s / %s\n", e.TodayExportText, e.TotalExportText)
	fmt.Printf("  usage      %s / %s\n", e.TodayUsageText, e.TotalUsageText)
	return nil
}

func cloudGridboss(args []string) error {
	fs := flag.NewFlagSet("cloud gridboss", flag.ExitOnError)
	format := fs.String("format", "text", "output: text|json")
	serial := serialFlag(fs)
	mk := cloudFlags(fs)
	fs.Parse(args)
	if err := requireSerial(*serial); err != nil {
		return err
	}
	c, err := mk()
	if err != nil {
		return err
	}
	m, err := c.MidboxRuntime(context.Background(), *serial)
	if err != nil {
		return err
	}
	if *format == "json" {
		return emitJSON(m.Raw)
	}
	fmt.Printf("gridboss %s  %s  (device time %s)\n", m.SerialNum, m.StatusText, m.Data.DeviceTime)
	fmt.Printf("  grid  %.1f V   ups  %.1f V   gen  %.1f V\n",
		float64(m.Data.GridRmsVolt)/10, float64(m.Data.UpsRmsVolt)/10, float64(m.Data.GenRmsVolt)/10)
	return nil
}

func cloudMode(args []string) error {
	fs := flag.NewFlagSet("cloud mode", flag.ExitOnError)
	format := fs.String("format", "text", "output: text|json")
	serial := serialFlag(fs)
	mk := cloudFlags(fs)
	fs.Parse(args)
	if err := requireSerial(*serial); err != nil {
		return err
	}
	c, err := mk()
	if err != nil {
		return err
	}
	flags, err := c.WorkingMode(context.Background(), *serial)
	if err != nil {
		return err
	}
	if *format == "json" {
		return json.NewEncoder(os.Stdout).Encode(flags)
	}
	names := make([]string, 0, len(flags))
	for k := range flags {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		on := "off"
		if flags[k] {
			on = "ON"
		}
		fmt.Printf("  %-40s %s\n", k, on)
	}
	return nil
}

func cloudReadHold(args []string) error {
	fs := flag.NewFlagSet("cloud read-hold", flag.ExitOnError)
	reg := fs.Int("reg", 0, "start hold register")
	count := fs.Int("count", 1, "register count")
	serial := serialFlag(fs)
	mk := cloudFlags(fs)
	fs.Parse(args)
	if err := requireSerial(*serial); err != nil {
		return err
	}
	c, err := mk()
	if err != nil {
		return err
	}
	out, err := c.ReadHold(context.Background(), *serial, *reg, *count)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
