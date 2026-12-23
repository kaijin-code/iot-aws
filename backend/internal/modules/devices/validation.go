package devices

import (
	"regexp"
	"strings"
)

var (
	deviceCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	thingNamePattern  = regexp.MustCompile(`^[A-Za-z0-9:_-]{1,128}$`)
)

func normalizeCreate(in CreateInput) (CreateInput, error) {
	in.DeviceCode = strings.TrimSpace(in.DeviceCode)
	in.Name = strings.TrimSpace(in.Name)
	in.DeviceType = strings.TrimSpace(in.DeviceType)
	in.Vendor = strings.TrimSpace(in.Vendor)
	in.Model = strings.TrimSpace(in.Model)
	in.FirmwareVersion = strings.TrimSpace(in.FirmwareVersion)
	in.ThingName = strings.TrimSpace(in.ThingName)

	if !deviceCodePattern.MatchString(in.DeviceCode) {
		return in, &ValidationError{Field: "deviceCode", Message: "设备编码需为 1～64 位字母、数字或 _ . -，且以字母或数字开头"}
	}
	if in.Name == "" || len([]rune(in.Name)) > 100 {
		return in, &ValidationError{Field: "name", Message: "设备名称必填，且不超过 100 个字符"}
	}
	if in.DeviceType == "" || len([]rune(in.DeviceType)) > 64 {
		return in, &ValidationError{Field: "deviceType", Message: "设备类型必填，且不超过 64 个字符"}
	}
	if len([]rune(in.Vendor)) > 64 || len([]rune(in.Model)) > 64 || len([]rune(in.FirmwareVersion)) > 64 {
		return in, &ValidationError{Field: "vendor", Message: "厂商、型号、固件版本均不超过 64 个字符"}
	}
	if !thingNamePattern.MatchString(in.ThingName) {
		return in, &ValidationError{Field: "thingName", Message: "Thing Name 需为 1～128 位字母、数字、冒号、下划线或连字符，不能包含 /"}
	}
	return in, nil
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return "", &ValidationError{Field: "name", Message: "设备名称必填，且不超过 100 个字符"}
	}
	return name, nil
}

func validateDeviceType(deviceType string) (string, error) {
	deviceType = strings.TrimSpace(deviceType)
	if deviceType == "" || len([]rune(deviceType)) > 64 {
		return "", &ValidationError{Field: "deviceType", Message: "设备类型必填，且不超过 64 个字符"}
	}
	return deviceType, nil
}

func validateOptionalField(field, value string) (string, error) {
	value = strings.TrimSpace(value)
	if len([]rune(value)) > 64 {
		return "", &ValidationError{Field: field, Message: "字段长度不超过 64 个字符"}
	}
	return value, nil
}
