package mapper

import "github.com/rdhmuhammad/apitester/pkg/logger"

type Mapper struct {
	logger logger.Logger
}

func NewMapper() Mapper {
	return Mapper{}
}

func NewMapperWithLogger(lg logger.Logger) Mapper {
	return Mapper{logger: lg}
}
