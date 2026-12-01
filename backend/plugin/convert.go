package plugin

import (
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin/pb"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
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
	return &pb.InfoResponse{Calls: stagesToPB(i.Calls), Name: i.Name, Stages: stagesToPB(i.Stages), Version: i.Version}
}

func infoFromPB(r *pb.InfoResponse) *backend.Info {
	return &backend.Info{Calls: nonEmpty(stagesFromPB(r.Calls)), Name: r.Name, Stages: stagesFromPB(r.Stages), Version: r.Version}
}

func requestToPB(r *backend.Request) *pb.AnalyzeRequest {
	return &pb.AnalyzeRequest{BpmRange: int32(r.BPMRange), Path: r.Path, PriorKey: int32(r.PriorKey), Stages: stagesToPB(r.Stages)}
}

func requestFromPB(r *pb.AnalyzeRequest) *backend.Request {
	return &backend.Request{BPMRange: int(r.BpmRange), Path: r.Path, PriorKey: int(r.PriorKey), Stages: stagesFromPB(r.Stages)}
}

func beatToPB(b grid.DetailedBeatInfo) *pb.Beat {
	return &pb.Beat{Bpm: uint32(b.BPM), Frac: uint32(b.Frac), Ms: b.Ms, Num: uint32(b.Num)}
}

func beatsFromPB(bs []*pb.Beat) ([]grid.DetailedBeatInfo, error) {
	out := make([]grid.DetailedBeatInfo, len(bs))
	for i, b := range bs {
		if b.Num > 0xffff || b.Bpm > 0xffff || b.Frac > 999 {
			return nil, errors.Newf("beat %d out of range: num %d, BPM*100 %d, µs %d", i, b.Num, b.Bpm, b.Frac)
		}
		out[i] = grid.DetailedBeatInfo{BPM: uint16(b.Bpm), Frac: uint16(b.Frac), Ms: b.Ms, Num: uint16(b.Num)}
	}
	return out, nil
}

func resultToPB(r *backend.Result) *pb.AnalyzeResponse {
	out := &pb.AnalyzeResponse{Beats: make([]*pb.Beat, len(r.Beats)), Bpm: r.BPM, Cues: cuesToPB(r.Cues), Key: keyToPB(r.Key),
		Loudness: loudnessToPB(r.Loudness), Pssi: r.PSSI, Waveform: r.Waveform}
	for i, b := range r.Beats {
		out.Beats[i] = beatToPB(b)
	}
	return out
}

func resultFromPB(r *pb.AnalyzeResponse) (*backend.Result, error) {
	beats, err := beatsFromPB(r.Beats)
	if err != nil {
		return nil, err
	}
	return &backend.Result{BPM: r.Bpm, Beats: beats, Cues: cuesFromPB(r.Cues), Key: keyFromPB(r.Key), Loudness: loudnessFromPB(r.Loudness),
		PSSI: nonEmpty(r.Pssi), Waveform: nonEmptyMap(r.Waveform)}, nil
}
