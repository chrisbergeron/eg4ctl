package cloud

import "encoding/json"

// Device is one row of /WManage/web/config/inverter/list.
type Device struct {
	SerialNum      string `json:"serialNum"`
	DatalogSn      string `json:"datalogSn"`
	DeviceTypeText string `json:"deviceTypeText"`
	StatusText     string `json:"statusText"`
	Lost           bool   `json:"lost"`
	PlantName      string `json:"plantName"`
	FwCode         string `json:"fwCode"`
	LastUpdateTime string `json:"lastUpdateTime"`
}

// Runtime holds the fields we decode from getInverterRuntime; Raw is the
// complete server response for --format json / forwarding. Voltage fields
// are deci-volts as served (vpv1=2957 → 295.7 V); power fields are watts.
type Runtime struct {
	SerialNum  string `json:"serialNum"`
	StatusText string `json:"statusText"`
	Lost       bool   `json:"lost"`
	FaultCode  int    `json:"faultCode"`
	WarnCode   int    `json:"warningCode"`
	DeviceTime string `json:"deviceTime"`

	Vpv1 int `json:"vpv1"`
	Vpv2 int `json:"vpv2"`
	Vpv3 int `json:"vpv3"`
	Ppv1 int `json:"ppv1"`
	Ppv2 int `json:"ppv2"`
	Ppv3 int `json:"ppv3"`

	SOC        int `json:"soc"`
	VBat       int `json:"vBat"`
	PCharge    int `json:"pCharge"`
	PDisCharge int `json:"pDisCharge"`
	PToGrid    int `json:"pToGrid"`
	PToUser    int `json:"pToUser"`
	PEps       int `json:"peps"`

	Raw json.RawMessage `json:"-"`
}

func (r *Runtime) setRaw(raw json.RawMessage) { r.Raw = raw }

// Energy holds getInverterEnergyInfo counters. The *Text fields are the
// kWh-scaled strings as served; integer fields are 0.1 kWh units.
type Energy struct {
	SerialNum            string `json:"serialNum"`
	SOC                  int    `json:"soc"`
	TodayYieldingText    string `json:"todayYieldingText"`
	TotalYieldingText    string `json:"totalYieldingText"`
	TodayChargingText    string `json:"todayChargingText"`
	TotalChargingText    string `json:"totalChargingText"`
	TodayDischargingText string `json:"todayDischargingText"`
	TotalDischargingText string `json:"totalDischargingText"`
	TodayImportText      string `json:"todayImportText"`
	TotalImportText      string `json:"totalImportText"`
	TodayExportText      string `json:"todayExportText"`
	TotalExportText      string `json:"totalExportText"`
	TodayUsageText       string `json:"todayUsageText"`
	TotalUsageText       string `json:"totalUsageText"`

	Raw json.RawMessage `json:"-"`
}

func (e *Energy) setRaw(raw json.RawMessage) { e.Raw = raw }

// MidboxRuntime is the GridBoss getMidboxRuntime response. The nested
// midboxData voltages are deci-volts (gridRmsVolt=2398 → 239.8 V).
type MidboxRuntime struct {
	SerialNum  string `json:"serialNum"`
	DatalogSn  string `json:"datalogSn"`
	StatusText string `json:"statusText"`
	Lost       bool   `json:"lost"`
	Data       struct {
		DeviceTime  string `json:"deviceTime"`
		GridRmsVolt int    `json:"gridRmsVolt"`
		UpsRmsVolt  int    `json:"upsRmsVolt"`
		GenRmsVolt  int    `json:"genRmsVolt"`
	} `json:"midboxData"`

	Raw json.RawMessage `json:"-"`
}

func (m *MidboxRuntime) setRaw(raw json.RawMessage) { m.Raw = raw }
