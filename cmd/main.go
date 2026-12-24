package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	wire "github.com/jeroenrinzema/psql-wire"
	"github.com/jeroenrinzema/psql-wire/codes"
	psqlerr "github.com/jeroenrinzema/psql-wire/errors"
)

const (
	ListenAddress = "0.0.0.0:5432"
	// pgAdmin 9.20's oldest supported server is PostgreSQL 14. Used when Gabi
	// does not return a server_version we can advertise on the wire.
	defaultServerVersion = "14.0"
)

func main() {
	url := os.Getenv("GABI_DOMAIN") + "/query"
	gabi := NewGabiClient(url)

	handler := NewGabiPgProxy(gabi)
	var srv *wire.Server
	auth := wire.ClearTextPassword(func(username, password string) (bool, error) {
		gabi.SetToken(password)
		if v := gabi.ServerVersion(); v != "" {
			srv.Version = v
		}
		return true, nil
	})

	var err error
	srv, err = wire.NewServer(wire.SimpleQuery(handler.Handle), wire.Version(defaultServerVersion))
	if err != nil {
		panic(err)
	}
	srv.Auth = auth
	log.Println("PostgreSQL server is up and running at " + ListenAddress)
	srv.ListenAndServe(ListenAddress)
}

type Body struct {
	Query string `json:"query"`
}

type Response struct {
	Result Results     `json:"result"`
	Error  interface{} `json:"error"`
}

type Results []Result

type Result []string

type GabiClient struct {
	client *http.Client
	token  string
	url    string
}

func (g *GabiClient) SetToken(token string) {
	g.token = token
}

func (g *GabiClient) Query(query string) (*Response, error) {
	body := Body{
		Query: query,
	}
	payload, err := json.Marshal(body)

	if err != nil {
		return nil, err
	}
	if g.token == "" {
		err := psqlerr.WithCode(errors.New("No token has been set"), codes.InvalidPassword)
		return nil, err
	}
	req, err := http.NewRequest("POST", g.url, bytes.NewBuffer(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	res, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		err := psqlerr.WithCode(errors.New("Gabi API returned status unauthorized code"), codes.InvalidPassword)
		return nil, err
	}
	response := &Response{}
	if res.StatusCode == http.StatusOK {
		bodyBytes, err := io.ReadAll(res.Body)
		if err != nil {
			return nil, err
		}

		err = json.Unmarshal(bodyBytes, response)
		if err != nil {
			return nil, err
		}
		if response.Result == nil {
			response.Result = Results{}
		}
		return response, nil
	}
	log.Println(fmt.Sprintf("StatusCode: %d, Query: %s", res.StatusCode, query))
	response.Result = Results{}
	return response, nil
}

func (g *GabiClient) ServerVersion() string {
	resp, err := g.Query("SELECT current_setting('server_version')")
	if err != nil || len(resp.Result) < 2 || len(resp.Result[1]) < 1 {
		return ""
	}
	return resp.Result[1][0]
}

func NewGabiClient(url string) *GabiClient {
	client := &http.Client{}
	return &GabiClient{
		client: client,
		url:    url,
	}
}

type GabiPgProxy struct {
	gabi *GabiClient
}

func NewGabiPgProxy(gabiClient *GabiClient) *GabiPgProxy {
	return &GabiPgProxy{
		gabi: gabiClient,
	}
}

func (h *GabiPgProxy) Handle(ctx context.Context, query string, writer wire.DataWriter, parameters []string) error {
	response, err := h.gabi.Query(query)
	if err != nil {
		log.Println("Gabi query returned an error", err)
		return err
	}
	if len(response.Result) == 0 {
		return writer.Complete("OK")
	}

	headers := response.Result[0]
	data := response.Result[1:]
	table, rows := typedResult(headers, data)
	if err := writer.Define(table); err != nil {
		return err
	}
	for _, row := range rows {
		if err := writer.Row(row); err != nil {
			return err
		}
	}

	return writer.Complete("OK")
}

func typedResult(headers []string, data Results) (wire.Columns, [][]any) {
	kinds := inferColumnKinds(headers, data)
	table := createTable(headers, kinds)
	rows := make([][]any, len(data))
	for i, values := range data {
		rows[i] = convertRow(values, kinds)
	}
	return table, rows
}

func createTable(headers []string, kinds []colKind) wire.Columns {
	columns := make(wire.Columns, 0, len(headers))
	for i, header := range headers {
		kind := kindText
		if i < len(kinds) {
			kind = kinds[i]
		}
		columns = append(columns, wire.Column{
			Table:  0,
			Name:   header,
			Oid:    kind.oid(),
			Width:  kind.width(),
			Format: wire.TextFormat,
		})
	}
	return columns
}
