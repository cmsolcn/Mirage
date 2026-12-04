package app

import (
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// controllerFromFile 从 Mihomo 配置文件中读取 controller 地址与 secret。
// live 配置可能损坏，任何读取/解析失败都只返回 ok=false，由调用方决定兜底行为。
func controllerFromFile(path string) (address, secret string, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", false
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", "", false
	}
	return controllerFromDoc(doc)
}

// controllerFromDoc 从配置树中提取 external-controller 与 secret。
func controllerFromDoc(doc map[string]any) (address, secret string, ok bool) {
	address = strings.TrimSpace(stringValue(doc["external-controller"]))
	secret = stringValue(doc["secret"])
	if address == "" {
		return "", "", false
	}
	return address, secret, true
}
