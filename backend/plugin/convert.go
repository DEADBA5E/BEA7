package plugin

import (
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin/pb"
	"github.com/DEADBA5E/DEADBEA7/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/loudness"
)

func stagesToPB(s []backend.Stage) []pb.Stage {
	out := make([]pb.Stage, len(s))
	for i, v := range s {
		out[i] = pb.Stage(v)
	}
	return out
}

func stagesFromPB(s []pb.Stage) []backend.Stage {
	out := make([]backend.Stage, len(s))
	for i, v := range s {
		out[i] = backend.Stage(v)
	}
	return out
}

func infoToPB(i *backend.Info) *pb.InfoResponse {
	return &pb.InfoResponse{Name: i.Name, Stages: stagesToPB(i.Stages), Version: i.Version}
}

func infoFromPB(r *pb.InfoResponse) *backend.Info {
	return &backend.Info{Name: r.Name, Stages: stagesFromPB(r.Stages), Version: r.Version}
}

func requestToPB(r *backend.Request) *pb.AnalyzeRequest {
	return &pb.AnalyzeRequest{BpmRange: int32(r.BPMRange), Path: r.Path, PriorKey: int32(r.PriorKey), Stages: stagesToPB(r.Stages)}
}

func requestFromPB(r *pb.AnalyzeRequest) *backend.Request {
	return &backend.Request{BPMRange: int(r.BpmRange), Path: r.Path, PriorKey: int(r.PriorKey), Stages: stagesFromPB(r.Stages)}
}

func resultToPB(r *backend.Result) *pb.AnalyzeResponse {
	out := &pb.AnalyzeResponse{Beats: make([]*pb.Beat, len(r.Beats)), Bpm: r.BPM, Pssi: r.PSSI, Waveform: r.Waveform}
	for i, b := range r.Beats {
		out.Beats[i] = &pb.Beat{Bpm: uint32(b.BPM), Frac: uint32(b.Frac), Ms: b.Ms, Num: uint32(b.Num)}
	}
	if r.Key != nil {
		k := int32(*r.Key)
		out.Key = &k
	}
	for _, c := range r.Cues {
		out.Cues = append(out.Cues, &pb.Cue{InFrame: int32(c.InFrame), InMpegAbs: int32(c.InMpegAbs), InMpegFrame: int32(c.InMpegFrame),
			InMsec: int32(c.InMsec), Kind: int32(c.Kind)})
	}
	if l := r.Loudness; l != nil {
		out.Loudness = &pb.Loudness{AutoGainDb: l.AutoGainDB, Gain: l.Gain, Lufs: l.LUFS, Peak: l.Peak, SamplePeak: l.SamplePeak}
	}
	return out
}

func resultFromPB(r *pb.AnalyzeResponse) (*backend.Result, error) {
	out := &backend.Result{BPM: r.Bpm, Beats: make([]grid.DetailedBeatInfo, len(r.Beats))}
	for i, b := range r.Beats {
		if b.Num > 0xffff || b.Bpm > 0xffff || b.Frac > 999 {
			return nil, errors.Newf("beat %d out of range: num %d, BPM*100 %d, µs %d", i, b.Num, b.Bpm, b.Frac)
		}
		out.Beats[i] = grid.DetailedBeatInfo{BPM: uint16(b.Bpm), Frac: uint16(b.Frac), Ms: b.Ms, Num: uint16(b.Num)}
	}
	if r.Key != nil {
		k := int(*r.Key)
		out.Key = &k
	}
	if len(r.Pssi) > 0 {
		out.PSSI = r.Pssi
	}
	for _, c := range r.Cues {
		out.Cues = append(out.Cues, backend.Cue{InFrame: int(c.InFrame), InMpegAbs: int(c.InMpegAbs), InMpegFrame: int(c.InMpegFrame),
			InMsec: int(c.InMsec), Kind: int(c.Kind)})
	}
	if len(r.Waveform) > 0 {
		out.Waveform = r.Waveform
	}
	if l := r.Loudness; l != nil {
		out.Loudness = &loudness.Result{AutoGainDB: l.AutoGainDb, Gain: l.Gain, LUFS: l.Lufs, Peak: l.Peak, SamplePeak: l.SamplePeak}
	}
	return out, nil
}
