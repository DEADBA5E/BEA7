package model

import (
	"io/fs"
	"path"

	"github.com/cockroachdb/errors"
)

const (
	CNNFile = "samplecnn.onnx"
	Dir     = "detect_cue_model"
	XGBFile = "cue_prediction_model_no_abs_position.onnx"
)

type Models struct {
	CNN  *CNN
	Tree *TreeEnsemble
}

func Open(fsys fs.FS, dir string) (*Models, error) {
	load := func(name string) (*graph, error) {
		b, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, errors.Wrap(err, "cue model")
		}
		g, err := parseModel(b)
		if err != nil {
			return nil, errors.Wrapf(err, "cue model %s", name)
		}
		return g, nil
	}
	gc, err := load(CNNFile)
	if err != nil {
		return nil, err
	}
	c, err := newCNN(gc)
	if err != nil {
		return nil, err
	}
	gx, err := load(XGBFile)
	if err != nil {
		return nil, err
	}
	t, err := newTreeEnsemble(gx)
	if err != nil {
		return nil, err
	}
	return &Models{CNN: c, Tree: t}, nil
}

func (m *Models) SetDOP(dop int) { m.CNN.DOP, m.Tree.DOP = dop, dop }

func (m *Models) Features(w []float32) ([]float32, error) { return m.CNN.Features(w, nil) }

func (m *Models) XGB(x []float64, n, width int) ([]float32, error) {
	return m.Tree.Predict(x, n, width)
}
