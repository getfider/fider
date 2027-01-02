package awsses

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	ses "github.com/aws/aws-sdk-go/service/sesv2"
	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/models/entity"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/services/email"
)

var ctx context.Context

var recipients []string

// failTo is an address the test server rejects
var failTo string

// reset points the SES client at a local server that records who each email is sent to
func reset(t *testing.T) {
	ctx = context.WithValue(context.Background(), app.TenantCtxKey, &entity.Tenant{
		Subdomain: "got",
	})
	recipients = make([]string, 0)
	failTo = ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		input := struct {
			Destination struct{ ToAddresses []string }
		}{}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		if len(input.Destination.ToAddresses) > 0 && input.Destination.ToAddresses[0] == failTo {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"Email address is not verified."}`))
			return
		}
		recipients = append(recipients, input.Destination.ToAddresses...)
		_, _ = w.Write([]byte(`{"MessageId":"1"}`))
	}))
	t.Cleanup(server.Close)

	bus.Init(Service{})
	sesClient = ses.New(session.Must(session.NewSession(&aws.Config{
		Credentials: credentials.NewStaticCredentials("id", "secret", ""),
		Region:      aws.String("us-east-1"),
		Endpoint:    aws.String(server.URL),
	})))
}

func TestBatch_SkipEmptyAddress(t *testing.T) {
	RegisterT(t)
	reset(t)
	email.SetAllowlist("")

	bus.Publish(ctx, &cmd.SendMail{
		From: dto.Recipient{Name: "Fider Test"},
		To: []dto.Recipient{
			{Name: "Jon Sow", Address: "jon.snow@got.com"},
			{Name: "Hodor", Address: ""},
			{Name: "Arya Stark", Address: "arya.stark@got.com"},
		},
		TemplateName: "echo_test",
		Props: dto.Props{
			"name": "Hello",
		},
	})

	Expect(recipients).Equals([]string{`"Jon Sow" <jon.snow@got.com>`, `"Arya Stark" <arya.stark@got.com>`})
}

func TestBatch_SkipBlockedAddress(t *testing.T) {
	RegisterT(t)
	reset(t)
	email.SetAllowlist("")
	email.SetBlocklist("^hodor@got.com$")
	defer email.SetBlocklist("")

	bus.Publish(ctx, &cmd.SendMail{
		From: dto.Recipient{Name: "Fider Test"},
		To: []dto.Recipient{
			{Name: "Jon Sow", Address: "jon.snow@got.com"},
			{Name: "Hodor", Address: "hodor@got.com"},
			{Name: "Arya Stark", Address: "arya.stark@got.com"},
		},
		TemplateName: "echo_test",
		Props: dto.Props{
			"name": "Hello",
		},
	})

	Expect(recipients).Equals([]string{`"Jon Sow" <jon.snow@got.com>`, `"Arya Stark" <arya.stark@got.com>`})
}

func TestBatch_FailedSendDoesNotStopBatch(t *testing.T) {
	RegisterT(t)
	reset(t)
	email.SetAllowlist("")
	failTo = `"Hodor" <hodor@got.com>`

	bus.Publish(ctx, &cmd.SendMail{
		From: dto.Recipient{Name: "Fider Test"},
		To: []dto.Recipient{
			{Name: "Jon Sow", Address: "jon.snow@got.com"},
			{Name: "Hodor", Address: "hodor@got.com"},
			{Name: "Arya Stark", Address: "arya.stark@got.com"},
		},
		TemplateName: "echo_test",
		Props: dto.Props{
			"name": "Hello",
		},
	})

	Expect(recipients).Equals([]string{`"Jon Sow" <jon.snow@got.com>`, `"Arya Stark" <arya.stark@got.com>`})
}
