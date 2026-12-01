package plugin

import (
	"context"

	"github.com/cockroachdb/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin/pb"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
)

func (s *server) stager() (backend.Stager, error) {
	st, ok := s.impl.(backend.Stager)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "the backend has no per-stage calls")
	}
	return st, nil
}

func stageStatus(ctx context.Context, err error) error {
	if errors.Is(err, backend.ErrUnimplemented) {
		return status.Error(codes.Unimplemented, err.Error())
	}
	return toStatus(ctx, err)
}

func audioToPB(a *backend.Audio) *pb.Audio { return &pb.Audio{Pcm: a.PCM, Source: a.Source} }

func audioFromPB(a *pb.Audio) *backend.Audio {
	if a == nil {
		return &backend.Audio{}
	}
	return &backend.Audio{PCM: a.Pcm, Source: a.Source}
}

func gridToPB(g *backend.Grid) *pb.Grid {
	out := &pb.Grid{Beats: make([]*pb.Beat, len(g.Beats)), Bpm: g.BPM}
	for i, b := range g.Beats {
		out.Beats[i] = beatToPB(b)
	}
	return out
}

func gridFromPB(g *pb.Grid) (*backend.Grid, error) {
	if g == nil {
		return &backend.Grid{}, nil
	}
	beats, err := beatsFromPB(g.Beats)
	if err != nil {
		return nil, err
	}
	return &backend.Grid{BPM: g.Bpm, Beats: beats}, nil
}

func loudnessToPB(l *loudness.Result) *pb.Loudness {
	if l == nil {
		return nil
	}
	return &pb.Loudness{AutoGainDb: l.AutoGainDB, Gain: l.Gain, Lufs: l.LUFS, Peak: l.Peak, SamplePeak: l.SamplePeak}
}

func loudnessFromPB(l *pb.Loudness) *loudness.Result {
	if l == nil {
		return nil
	}
	return &loudness.Result{AutoGainDB: l.AutoGainDb, Gain: l.Gain, LUFS: l.Lufs, Peak: l.Peak, SamplePeak: l.SamplePeak}
}

func cuesToPB(cs []backend.Cue) []*pb.Cue {
	var out []*pb.Cue
	for _, c := range cs {
		out = append(out, &pb.Cue{InFrame: int32(c.InFrame), InMpegAbs: int32(c.InMpegAbs), InMpegFrame: int32(c.InMpegFrame),
			InMsec: int32(c.InMsec), Kind: int32(c.Kind)})
	}
	return out
}

func cuesFromPB(cs []*pb.Cue) []backend.Cue {
	var out []backend.Cue
	for _, c := range cs {
		out = append(out, backend.Cue{InFrame: int(c.InFrame), InMpegAbs: int(c.InMpegAbs), InMpegFrame: int(c.InMpegFrame),
			InMsec: int(c.InMsec), Kind: int(c.Kind)})
	}
	return out
}

func keyToPB(k *int) *int32 {
	if k == nil {
		return nil
	}
	v := int32(*k)
	return &v
}

func keyFromPB(k *int32) *int {
	if k == nil {
		return nil
	}
	v := int(*k)
	return &v
}

func nonEmpty[T any](b []T) []T {
	if len(b) == 0 {
		return nil
	}
	return b
}

func nonEmptyMap(m map[string][]byte) map[string][]byte {
	if len(m) == 0 {
		return nil
	}
	return m
}

func (s *server) Decode(ctx context.Context, r *pb.DecodeRequest) (*pb.Audio, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	a, err := st.Decode(ctx, r.Path, r.Dir)
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return audioToPB(a), nil
}

func (s *server) Beats(ctx context.Context, r *pb.BeatsRequest) (*pb.Grid, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	g, err := st.Beats(ctx, audioFromPB(r.Audio), int(r.BpmRange))
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return gridToPB(g), nil
}

func (s *server) Key(ctx context.Context, r *pb.KeyRequest) (*pb.KeyResponse, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	g, err := gridFromPB(r.Grid)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	k, err := st.Key(ctx, audioFromPB(r.Audio), g)
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return &pb.KeyResponse{Key: keyToPB(k)}, nil
}

func (s *server) Phrase(ctx context.Context, r *pb.PhraseRequest) (*pb.PhraseResponse, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	g, err := gridFromPB(r.Grid)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	p, err := st.Phrase(ctx, audioFromPB(r.Audio), g, int(r.PriorKey))
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return &pb.PhraseResponse{Pssi: p}, nil
}

func (s *server) Cues(ctx context.Context, r *pb.CuesRequest) (*pb.CuesResponse, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	g, err := gridFromPB(r.Grid)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	cs, err := st.Cues(ctx, audioFromPB(r.Audio), g, r.Pssi)
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return &pb.CuesResponse{Cues: cuesToPB(cs)}, nil
}

func (s *server) Waveform(ctx context.Context, r *pb.AudioRequest) (*pb.WaveformResponse, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	w, err := st.Waveform(ctx, audioFromPB(r.Audio))
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return &pb.WaveformResponse{Waveform: w}, nil
}

func (s *server) Loudness(ctx context.Context, r *pb.AudioRequest) (*pb.LoudnessResponse, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	l, err := st.Loudness(ctx, audioFromPB(r.Audio))
	if err != nil {
		return nil, stageStatus(ctx, err)
	}
	return &pb.LoudnessResponse{Loudness: loudnessToPB(l)}, nil
}

func (s *server) Release(ctx context.Context, r *pb.AudioRequest) (*pb.ReleaseResponse, error) {
	st, err := s.stager()
	if err != nil {
		return nil, err
	}
	if err := st.Release(ctx, audioFromPB(r.Audio)); err != nil {
		return nil, stageStatus(ctx, err)
	}
	return &pb.ReleaseResponse{}, nil
}

func (c *client) stageErr(ctx context.Context, err error) error {
	if s, ok := status.FromError(err); ok && s.Code() == codes.Unimplemented {
		return errors.Mark(errors.Newf("%s: %s", c.path, s.Message()), backend.ErrUnimplemented)
	}
	return c.fromStatus(ctx, err)
}

func (c *client) Decode(ctx context.Context, path, dir string) (*backend.Audio, error) {
	a, err := c.rpc.Decode(ctx, &pb.DecodeRequest{Dir: dir, Path: path})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	return audioFromPB(a), nil
}

func (c *client) Beats(ctx context.Context, a *backend.Audio, bpmRange int) (*backend.Grid, error) {
	g, err := c.rpc.Beats(ctx, &pb.BeatsRequest{Audio: audioToPB(a), BpmRange: int32(bpmRange)})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	out, err := gridFromPB(g)
	if err != nil {
		return nil, errors.Wrap(err, c.path)
	}
	return out, nil
}

func (c *client) Key(ctx context.Context, a *backend.Audio, g *backend.Grid) (*int, error) {
	r, err := c.rpc.Key(ctx, &pb.KeyRequest{Audio: audioToPB(a), Grid: gridToPB(g)})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	return keyFromPB(r.Key), nil
}

func (c *client) Phrase(ctx context.Context, a *backend.Audio, g *backend.Grid, priorKey int) ([]byte, error) {
	r, err := c.rpc.Phrase(ctx, &pb.PhraseRequest{Audio: audioToPB(a), Grid: gridToPB(g), PriorKey: int32(priorKey)})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	return nonEmpty(r.Pssi), nil
}

func (c *client) Cues(ctx context.Context, a *backend.Audio, g *backend.Grid, pssi []byte) ([]backend.Cue, error) {
	r, err := c.rpc.Cues(ctx, &pb.CuesRequest{Audio: audioToPB(a), Grid: gridToPB(g), Pssi: pssi})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	return cuesFromPB(r.Cues), nil
}

func (c *client) Waveform(ctx context.Context, a *backend.Audio) (map[string][]byte, error) {
	r, err := c.rpc.Waveform(ctx, &pb.AudioRequest{Audio: audioToPB(a)})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	return nonEmptyMap(r.Waveform), nil
}

func (c *client) Loudness(ctx context.Context, a *backend.Audio) (*loudness.Result, error) {
	r, err := c.rpc.Loudness(ctx, &pb.AudioRequest{Audio: audioToPB(a)})
	if err != nil {
		return nil, c.stageErr(ctx, err)
	}
	return loudnessFromPB(r.Loudness), nil
}

func (c *client) Release(ctx context.Context, a *backend.Audio) error {
	if _, err := c.rpc.Release(ctx, &pb.AudioRequest{Audio: audioToPB(a)}); err != nil {
		return c.stageErr(ctx, err)
	}
	return nil
}
