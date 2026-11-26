package lib

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// maxFormBytes caps a QUERY or POST body the filter forms may send.
const maxFormBytes = 10 << 20

// requestValues is the form fields of r. A QUERY reads the body; a GET reads the URL query.
func requestValues(r *http.Request) (url.Values, error) {
	if r.Method == httplib.MethodQuery {
		values, err := queryBody(r)
		if err != nil {
			return nil, err
		}
		// for and exclude often sit on the action URL, so fill any body gaps from the query string.
		for key, vals := range r.URL.Query() {
			if values.Get(key) == "" && len(vals) > 0 {
				values[key] = vals
			}
		}
		return values, nil
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Query(), nil
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil && r.Header.Get("Content-Type") != "" {
		return nil, err
	}
	if media == "multipart/form-data" {
		if err := r.ParseMultipartForm(maxFormBytes); err != nil {
			return nil, err
		}
		if r.MultipartForm == nil {
			return url.Values{}, nil
		}
		return r.MultipartForm.Value, nil
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return r.PostForm, nil
}

func queryBody(r *http.Request) (url.Values, error) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return url.Values{}, nil
	}
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	switch media {
	case "multipart/form-data":
		boundary := params["boundary"]
		if boundary == "" {
			return nil, http.ErrMissingBoundary
		}
		reader := multipart.NewReader(io.LimitReader(r.Body, maxFormBytes+1), boundary)
		form, err := reader.ReadForm(maxFormBytes)
		if err != nil {
			return nil, err
		}
		return form.Value, nil
	case "application/x-www-form-urlencoded":
		body, err := io.ReadAll(io.LimitReader(r.Body, maxFormBytes+1))
		if err != nil {
			return nil, err
		}
		if len(body) > maxFormBytes {
			return nil, errors.New("query body is too large")
		}
		return url.ParseQuery(string(body))
	default:
		return url.Values{}, nil
	}
}
