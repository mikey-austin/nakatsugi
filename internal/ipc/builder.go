package ipc

import (
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
)

func NewHostCheckResultMsg(hostId int,
	latency time.Duration,
	status HostStatus,
	success int,
	failed int,
	unknown int,
	total int) *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_HostCheckResultMsg{
			HostCheckResultMsg: &HostCheckResultMessage{
				HostId:  int32(hostId),
				Latency: durationpb.New(latency),
				Status:  status,
				Success: int32(success),
				Failed:  int32(failed),
				Unknown: int32(unknown),
				Total:   int32(total),
			}}}
}

func NewStartConfigReloadMsg(generation int32) *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_StartConfigReloadMsg{
			StartConfigReloadMsg: &StartConfigReloadMessage{
				Generation: generation}}}
}

func NewPrepareConfigReloadMsg(generation int32) *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_PrepareConfigReloadMsg{
			PrepareConfigReloadMsg: &PrepareConfigReloadMessage{
				Generation: generation}}}
}

func NewCommitConfigReloadMsg(generation int32) *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_CommitConfigReloadMsg{
			CommitConfigReloadMsg: &CommitConfigReloadMessage{
				Generation: generation}}}
}

func NewConfigReloadReadyMsg(generation int32, ready bool) *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_ConfigReloadReadyMsg{
			ConfigReloadReadyMsg: &ConfigReloadReadyMessage{
				Generation: generation,
				Ready:      ready,
			}}}
}

func NewHeartBeatMsg() *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_HeartBeatMsg{
			HeartBeatMsg: &HeartBeatMessage{}}}
}

func NewShutdownMsg() *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_ShutdownMsg{
			ShutdownMsg: &ShutdownMessage{}}}
}

func NewSetTableMsg(generation int32, table *Table) *IpcMessage {
	return &IpcMessage{
		Payload: &IpcMessage_SetTableMsg{
			SetTableMsg: &SetTableMessage{
				Generation: generation,
				Table:      table}}}
}
