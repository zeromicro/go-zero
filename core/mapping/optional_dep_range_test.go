package mapping

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUnmarshalOptionalDepKeepsRange(t *testing.T) {
	type config struct {
		Dep string `json:"dep,optional"`
		X   int    `json:"x,optional=dep,range=[1:10]"`
	}

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:  "x in range",
			input: `{"dep":"yes","x":5}`,
		},
		{
			name:    "x above range",
			input:   `{"dep":"yes","x":100}`,
			wantErr: true,
		},
		{
			name:    "x below range",
			input:   `{"dep":"yes","x":0}`,
			wantErr: true,
		},
		{
			name:  "both absent",
			input: `{}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var v config
			err := UnmarshalJsonBytes([]byte(test.input), &v)
			if test.wantErr {
				assert.ErrorIs(t, err, errNumberRange)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestUnmarshalOptionalDepKeepsInherit(t *testing.T) {
	type endpoint struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	type service struct {
		Dep      string   `json:"dep,optional"`
		Endpoint endpoint `json:"endpoint,optional=dep,inherit"`
	}
	var cfg struct {
		Endpoint endpoint `json:"endpoint"`
		Service  service  `json:"service"`
	}

	input := []byte(`{
		"endpoint": {"host": "localhost", "port": 8080},
		"service": {"dep": "yes", "endpoint": {"port": 8888}}
	}`)
	if assert.NoError(t, UnmarshalJsonBytes(input, &cfg)) {
		assert.Equal(t, endpoint{Host: "localhost", Port: 8888}, cfg.Service.Endpoint)
	}
}
