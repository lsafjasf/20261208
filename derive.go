package groupdep

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// hashID 以业务键的 SHA-256 前 8 位十六进制作为确定性短 ID 后缀，
// 使同一幂等键在固定时钟下始终得到同一单据号（与台账转录一致）。
func hashID(prefix, key string) string {
	sum := sha256.Sum256([]byte(key))
	return prefix + hex.EncodeToString(sum[:4])
}

func transferID(key string) string { return hashID("TR-", key) }

func notificationID(key string) string { return hashID("NTF-", key) }

// autoTransferKey 是未显式提供 -key 时的移交幂等键：同一依赖项、同一接收人
// 重复提交会命中同一请求，而不是新建单据。
func autoTransferKey(itemID, toMemberID string) string {
	return "auto:" + itemID + ":" + toMemberID
}

func requestedNotifKey(transferID, receiverID string) string {
	return "transfer-requested:" + transferID + ":" + receiverID
}

func confirmedNotifKey(transferID, recipientID string) string {
	return "transfer-confirmed:" + transferID + ":" + recipientID
}

// nowRFC3339 返回用于台账时间戳的时间字符串：-now 显式给定则原样使用，
// 否则取本地时区当前时间的 RFC3339 形式。
func nowRFC3339(explicit string) string {
	if explicit != "" {
		if _, err := time.Parse(time.RFC3339, explicit); err == nil {
			return explicit
		}
		// 容忍只给日期/其他常见格式时退回当前时间，避免写入非法时间。
	}
	return time.Now().Format(time.RFC3339)
}
