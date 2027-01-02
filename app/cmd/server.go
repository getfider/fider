package cmd

import (
	"context"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"

	"github.com/getfider/fider/app/jobs"
	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/models/query"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/env"
	"github.com/getfider/fider/app/pkg/errors"
	"github.com/getfider/fider/app/pkg/log"
	"github.com/getfider/fider/app/pkg/web"
	"github.com/robfig/cron"

	_ "github.com/getfider/fider/app/services/blob/fs"
	_ "github.com/getfider/fider/app/services/blob/s3"
	_ "github.com/getfider/fider/app/services/blob/sql"
	_ "github.com/getfider/fider/app/services/email/awsses"
	_ "github.com/getfider/fider/app/services/email/mailgun"
	_ "github.com/getfider/fider/app/services/email/smtp"
	_ "github.com/getfider/fider/app/services/httpclient"
	_ "github.com/getfider/fider/app/services/log/console"
	_ "github.com/getfider/fider/app/services/log/file"
	_ "github.com/getfider/fider/app/services/log/sql"
	_ "github.com/getfider/fider/app/services/oauth"
	_ "github.com/getfider/fider/app/services/sqlstore/postgres"
	_ "github.com/getfider/fider/app/services/userlist"
	_ "github.com/getfider/fider/app/services/webhook"
)

// RunServer starts the Fider Server
// Returns an exitcode, 0 for OK and 1 for ERROR
func RunServer() int {
	svcs := bus.Init()
	ctx := log.WithProperty(context.Background(), log.PropertyKeyTag, "BOOTSTRAP")
	for _, s := range svcs {
		log.Debugf(ctx, "Service '@{ServiceCategory}.@{ServiceName}' has been initialized.", dto.Props{
			"ServiceCategory": s.Category(),
			"ServiceName":     s.Name(),
		})
	}

	if strings.HasPrefix(strings.ToUpper(env.Config.GoogleAnalytics), "UA-") {
		log.Warn(ctx, "GOOGLE_ANALYTICS is set to a Universal Analytics ID, which Google no longer supports. Replace it with a Google Analytics 4 Measurement ID (G-XXXXXXXXXX).")
	}

	custom := env.Config.OAuth.Custom
	if custom.ClientID != "" || custom.Secret != "" || custom.TokenURL != "" {
		if env.IsMultiHostMode() {
			log.Warn(ctx, "OAUTH_CUSTOM_CLIENTID, OAUTH_CUSTOM_SECRET and OAUTH_CUSTOM_TOKENURL are ignored when HOST_MODE is multi.")
		} else if !env.HasCustomOAuthSecret() {
			log.Warn(ctx, "OAUTH_CUSTOM_CLIENTID, OAUTH_CUSTOM_SECRET and OAUTH_CUSTOM_TOKENURL must all be set, otherwise they are ignored and the stored Client Secret and Token URL are used.")
		}
	}
	if custom.ProfileURL != "" {
		if env.IsMultiHostMode() {
			log.Warn(ctx, "OAUTH_CUSTOM_PROFILEURL is ignored when HOST_MODE is multi.")
		} else if !env.HasCustomOAuthSecret() {
			log.Warn(ctx, "OAUTH_CUSTOM_PROFILEURL is ignored unless OAUTH_CUSTOM_CLIENTID, OAUTH_CUSTOM_SECRET and OAUTH_CUSTOM_TOKENURL are all set.")
		}
	}

	copyEtcFiles(ctx)
	startJobs(ctx)

	e := routes(web.New())
	go e.Start(env.Config.Host + ":" + env.Config.Port)
	return listenSignals(e)
}

// Starts all scheduled jobs
func startJobs(ctx context.Context) {
	c := cron.New()
	_ = c.AddJob(jobs.NewJob(ctx, "PurgeExpiredNotificationsJob", jobs.PurgeExpiredNotificationsJobHandler{}))
	_ = c.AddJob(jobs.NewJob(ctx, "EmailSupressionJob", jobs.EmailSupressionJobHandler{}))
	_ = c.AddJob(jobs.NewJob(ctx, "DeleteScheduledTenantsJob", jobs.DeleteScheduledTenantsJobHandler{}))

	c.Start()
}

// on startup, copy all etc/ files from configured blob storage into local etc/ folder
// this can be used to avoid having to mount volumes on ephemeral environments
func copyEtcFiles(ctx context.Context) {
	q := &query.ListBlobs{Prefix: "etc/"}
	if err := bus.Dispatch(ctx, q); err != nil {
		panic(errors.Wrap(err, "failed to list etc/ blobs"))
	}

	if len(q.Result) == 0 {
		log.Debug(ctx, "No etc/ files to copy")
		return
	}

	for _, blobKey := range q.Result {
		getBlob := &query.GetBlobByKey{Key: blobKey}
		if err := bus.Dispatch(ctx, getBlob); err != nil {
			panic(errors.Wrap(err, "failed to get blob by key '%s'", blobKey))
		}
		if err := os.MkdirAll(path.Dir(blobKey), 0774); err != nil {
			panic(errors.Wrap(err, "failed to create dir"))
		}
		if err := os.WriteFile(blobKey, getBlob.Result.Content, 0774); err != nil {
			panic(errors.Wrap(err, "failed to write blob '%s'", blobKey))
		}

		log.Debugf(ctx, "Copied '@{BlobKey}' to etc/ folder.", dto.Props{
			"BlobKey": blobKey,
		})
	}
}

func listenSignals(e *web.Engine) int {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, append([]os.Signal{syscall.SIGTERM, syscall.SIGINT}, extraSignals...)...)
	for {
		s := <-signals
		switch s {
		case syscall.SIGINT, syscall.SIGTERM:
			err := e.Stop()
			if err != nil {
				return 1
			}
			return 0
		default:
			ret := handleExtraSignal(s, e)
			if ret >= 0 {
				return ret
			}
		}
	}
}
