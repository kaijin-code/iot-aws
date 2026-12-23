# V1.0 Web 控制台采用公网 IP + HTTP，不申请域名

V1.0 以功能全通为目标，不购买域名、不启用 Web HTTPS：Web 控制台通过 Lightsail 静态公网 IP + HTTP 访问，接受登录凭证明文传输的风险，并以 Lightsail 防火墙仅放行管理员固定公网 IP 访问 80 端口缓解。设备侧 MQTT/TLS 与 AWS IoT Core 链路不受影响；后续需要公网 HTTPS 时再购买域名并由 Caddy 自动签发证书。
