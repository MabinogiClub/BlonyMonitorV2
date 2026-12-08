package packet

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const dotNetUnixEpochMilliseconds = int64(62_135_596_800_000)

type ConditionDetailValue struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

func ParseConditionDetails(raw string) map[string]ConditionDetailValue {
	details := make(map[string]ConditionDetailValue)
	for _, part := range strings.Split(raw, ";") {
		if part == "" {
			continue
		}
		fields := strings.SplitN(part, ":", 3)
		if len(fields) != 3 || fields[0] == "" {
			continue
		}
		details[fields[0]] = ConditionDetailValue{Type: fields[1], Value: fields[2]}
	}
	return details
}

// extractMCAGT 从packet的[3]字段string中提取MCAGT值
// 格式示例: "...MCAGT:8:63905989472526;..."
func extractMCAGT(s string) (int64, error) {
	// 按分号分割
	parts := strings.Split(s, ";")
	for _, part := range parts {
		// 查找包含MCAGT的部分
		if strings.HasPrefix(part, "MCAGT:") {
			// 按冒号分割，格式是 MCAGT:8:63905989472526
			subParts := strings.Split(part, ":")
			if len(subParts) >= 3 {
				// 取最后一个部分（数值）
				value, err := strconv.ParseInt(subParts[2], 10, 64)
				if err != nil {
					return 0, fmt.Errorf("failed to parse MCAGT value: %v", err)
				}
				return value, nil
			}
		}
	}
	return 0, fmt.Errorf("MCAGT not found in string")
}

func extractDurationSeconds(details map[string]ConditionDetailValue) int64 {
	detail, ok := details["DURA"]
	if !ok {
		return 0
	}
	durationMillis, err := strconv.ParseInt(detail.Value, 10, 64)
	if err != nil || durationMillis <= 0 {
		return 0
	}
	return (durationMillis + 999) / 1000
}

// ConditionStackCount returns the current stack count of a stacking status
// (MCSTCT), or 0 when the status does not report one.
func ConditionStackCount(details map[string]ConditionDetailValue) int {
	detail, ok := details["MCSTCT"]
	if !ok {
		return 0
	}
	count, err := strconv.Atoi(detail.Value)
	if err != nil || count < 0 {
		return 0
	}
	return count
}

func extractConditionDurationSeconds(ccID uint32, details map[string]ConditionDetailValue) int64 {
	// Hanged Man (1026) stores the card-level duration in ACCVV1 as seconds;
	// unlike ordinary timed conditions it has no DURA field.
	if ccID == 1026 {
		if detail, ok := details["ACCVV1"]; ok {
			seconds, err := strconv.ParseFloat(detail.Value, 64)
			if err == nil && seconds > 0 {
				return int64(math.Ceil(seconds))
			}
		}
	}
	return extractDurationSeconds(details)
}

func durationFromDisableAt(disableAt int64, packetAt time.Time) int64 {
	remainingMilliseconds := remainingMillisecondsFromDisableAt(disableAt, packetAt)
	if remainingMilliseconds <= 0 {
		return 0
	}

	// Condition 63 durations are defined in whole minutes. Rounding also absorbs
	// the small clock difference between the game server and the capture host.
	const minuteMilliseconds = int64(time.Minute / time.Millisecond)
	minutes := (remainingMilliseconds + minuteMilliseconds/2) / minuteMilliseconds
	if minutes <= 0 {
		return 0
	}
	return minutes * 60
}

func remainingMillisecondsFromDisableAt(disableAt int64, packetAt time.Time) int64 {
	if disableAt <= dotNetUnixEpochMilliseconds || packetAt.IsZero() {
		return 0
	}
	_, zoneOffset := packetAt.Zone()
	packetWallMilliseconds := packetAt.UnixMilli() + dotNetUnixEpochMilliseconds + int64(zoneOffset)*1000
	return disableAt - packetWallMilliseconds
}

func remainingDurationSeconds(disableAt int64, packetAt time.Time) int64 {
	remainingMilliseconds := remainingMillisecondsFromDisableAt(disableAt, packetAt)
	if remainingMilliseconds <= 0 {
		return 0
	}
	return (remainingMilliseconds + 999) / 1000
}

// RemainingSecondsUntil returns how long a condition still lasts at the given
// local time, or 0 when disableAt is not an end time. Unlike a duration taken
// from the packet details it depends on the capture host's clock.
func RemainingSecondsUntil(disableAt int64, at time.Time) int64 {
	return remainingDurationSeconds(disableAt, at)
}

type CharacterConditionPacket struct {
	Id        uint64
	IsEnable  bool
	DetailRaw string
	Details   map[string]ConditionDetailValue
	EntityCharacterCondition
}

func ParseCharacterConditionPacket(p *GamePacket) (*CharacterConditionPacket, error) {
	if len(p.Msg) < 2 {
		return nil, fmt.Errorf("ParseCharacterConditionPacket: packet too short")
	}
	if p.Msg[0].Type() != MessageElemTypeByte {
		return nil, fmt.Errorf("ParseCharacterConditionPacket: isEnable has unexpected type %v", p.Msg[0].Type())
	}
	if p.Msg[1].Type() != MessageElemTypeInt {
		return nil, fmt.Errorf("ParseCharacterConditionPacket: ccId has unexpected type %v", p.Msg[1].Type())
	}

	isEnable := p.Msg[0].Data().(uint8) != 0
	ccId := p.Msg[1].Data().(uint32)

	if !isEnable {
		v := &CharacterConditionPacket{
			Id:       p.Id,
			IsEnable: false,
			EntityCharacterCondition: EntityCharacterCondition{
				CCId: ccId,
			},
		}

		return v, nil
	}

	if len(p.Msg) < 5 {
		return nil, fmt.Errorf("ParseCharacterConditionPacket: packet too short2")
	}

	if p.Msg[2].Type() != MessageElemTypeLong {
		return nil, fmt.Errorf("ParseCharacterConditionPacket: disableAt has unexpected type %v", p.Msg[2].Type())
	}
	if p.Msg[4].Type() != MessageElemTypeLong {
		return nil, fmt.Errorf("ParseCharacterConditionPacket: attackerId has unexpected type %v", p.Msg[4].Type())
	}

	disableAtRaw := p.Msg[2].Data().(uint64)
	attackerId := p.Msg[4].Data().(uint64)

	// 直接保存 Mabinogi 毫秒时间戳，不转换为 Unix 时间戳
	disableAt := int64(disableAtRaw)

	// 尝试从[3]字段提取MCAGT并计算duration
	var duration int64
	var detailRaw string
	var details map[string]ConditionDetailValue
	if len(p.Msg) > 3 && p.Msg[3].Type() == MessageElemTypeString {
		detailRaw = p.Msg[3].Data().(string)
		details = ParseConditionDetails(detailRaw)
		if mcagt, err := extractMCAGT(detailRaw); err == nil {
			// 计算duration = (SBT - MCAGT) / 1000（秒）
			duration = (disableAt - mcagt) / 1000
		}
		if duration <= 0 {
			duration = extractConditionDurationSeconds(ccId, details)
		}
		if duration <= 0 && ccId == 63 {
			duration = durationFromDisableAt(disableAt, p.At)
		}
	}

	v := &CharacterConditionPacket{
		Id:        p.Id,
		IsEnable:  true,
		DetailRaw: detailRaw,
		Details:   details,
		EntityCharacterCondition: EntityCharacterCondition{
			CCId:       ccId,
			DisableAt:  disableAt,
			AttackerId: attackerId,
			Duration:   duration,
		},
	}

	return v, nil
}
