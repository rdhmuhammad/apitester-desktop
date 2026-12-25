package bootstrap

import (
	"context"
	"os"

	grpcadapter "github.com/rdhmuhammad/apitester/internal/adapter/grpc"
	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/requestruntime"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/shared/api"
	"google.golang.org/grpc"
)

// Register wires all gRPC services and background warmup hooks onto app.
func Register(app *api.Api) {
	app.ConfigureGRPC(func(conn api.Conns) *grpc.Server {
		return grpcadapter.NewServer(conn.Logger, os.Getenv("APITESTER_LAUNCH_TOKEN"))
	})
	app.RegisterGRPC(func(conn api.Conns, reg grpc.ServiceRegistrar) {
		colService := collectionService.NewUsecase(conn.Logger, conn.DB)
		scriptService := scriptruntime.NewUsecase(conn.Logger)
		go func() {
			_ = scriptService.Warmup(context.Background())
		}()
		schemaRepo, err := db.NewRepository[requestruntime.GraphQLSchema](conn.DB, db.WithBucketName("GraphQLSchema"))
		if err != nil {
			elog.Panicf(elog.EIDGenericError, "failed to initialize the GraphQL schema repo: %v", err)
		}
		runtimeService := requestruntime.NewUsecase(conn.Logger, colService, scriptService, requestruntime.WithSchemaStore(schemaRepo))

		apitesterv1.RegisterProjectServiceServer(reg, grpcadapter.NewProjectHandler(conn.Logger, conn.DB))
		apitesterv1.RegisterEnvironmentServiceServer(reg, grpcadapter.NewEnvironmentHandler(conn.Logger, conn.DB))
		apitesterv1.RegisterTestSuiteServiceServer(reg, grpcadapter.NewTestSuiteHandler(conn.Logger, conn.DB))
		apitesterv1.RegisterTreeServiceServer(reg, grpcadapter.NewTreeHandler(conn.Logger, conn.DB))
		apitesterv1.RegisterRuntimeServiceServer(reg, grpcadapter.NewRuntimeHandler(conn.Logger, runtimeService, scriptService))
		apitesterv1.RegisterCollectionServiceServer(reg, grpcadapter.NewCollectionHandler(conn.Logger, conn.DB))
		apitesterv1.RegisterRestRequestServiceServer(reg, grpcadapter.NewRestRequestHandler(conn.Logger, conn.DB))
		apitesterv1.RegisterDocumentationServiceServer(reg, grpcadapter.NewDocumentationHandler(conn.Logger, conn.DB))
	})
}
