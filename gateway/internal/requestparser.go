package internal

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/fullstorydev/grpcurl"
	"github.com/golang/protobuf/jsonpb"
	"github.com/golang/protobuf/proto"
	"github.com/jhump/protoreflect/desc"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/pathvar"
)

// NewRequestParser creates a new request parser from the given http.Request and resolver.
func NewRequestParser(r *http.Request, resolver jsonpb.AnyResolver) (grpcurl.RequestParser, error) {
	vars := pathvar.Vars(r)
	params, err := httpx.GetFormValues(r)
	if err != nil {
		return nil, err
	}

	for k, v := range vars {
		params[k] = v
	}

	body, ok := getBody(r)
	if !ok {
		return &paramRequestParser{data: params, resolver: resolver}, nil
	}

	if len(params) == 0 {
		return buildJsonRequestParserFromReader(body, resolver)
	}

	m := make(map[string]any)
	if err := json.NewDecoder(body).Decode(&m); err != nil && err != io.EOF {
		return nil, err
	}

	for k, v := range params {
		m[k] = v
	}

	return &paramRequestParser{data: m, resolver: resolver}, nil
}

// Form values arrive as []string. Only Next knows whether the target field
// expects a scalar or a list, including for dynamically loaded messages.
type paramRequestParser struct {
	data     map[string]any
	resolver jsonpb.AnyResolver
	parser   grpcurl.RequestParser
}

func (p *paramRequestParser) Next(msg proto.Message) error {
	if p.parser == nil {
		md, err := desc.LoadMessageDescriptorForMessage(msg)
		if err != nil {
			return err
		}
		for name, value := range p.data {
			values, ok := value.([]string)
			if !ok || len(values) != 1 {
				continue
			}
			field := md.FindFieldByName(name)
			if field == nil {
				field = md.FindFieldByJSONName(name)
			}
			if field != nil && !field.IsRepeated() {
				p.data[name] = values[0]
			}
		}
		p.parser, err = buildJsonRequestParserFromMap(p.data, p.resolver)
		if err != nil {
			return err
		}
		p.data = nil
	}
	return p.parser.Next(msg)
}

func (p *paramRequestParser) NumRequests() int {
	if p.parser == nil {
		return 0
	}
	return p.parser.NumRequests()
}

func buildJsonRequestParserFromMap(data map[string]any, resolver jsonpb.AnyResolver) (
	grpcurl.RequestParser, error) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(data); err != nil {
		return nil, err
	}

	return buildJsonRequestParserFromReader(&buf, resolver)
}

// buildJsonRequestParserFromReader creates a JSON request parser with ignoring unknown fields.
func buildJsonRequestParserFromReader(data io.Reader, resolver jsonpb.AnyResolver) (
	grpcurl.RequestParser, error) {
	unmarshaler := jsonpb.Unmarshaler{
		AllowUnknownFields: true,
		AnyResolver:        resolver,
	}

	return grpcurl.NewJSONRequestParserWithUnmarshaler(data, unmarshaler), nil
}

func getBody(r *http.Request) (io.Reader, bool) {
	if r.Body == nil {
		return nil, false
	}

	if r.ContentLength == 0 {
		return nil, false
	}

	if r.ContentLength > 0 {
		return r.Body, true
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r.Body); err != nil {
		return nil, false
	}

	if buf.Len() > 0 {
		return &buf, true
	}

	return nil, false
}
