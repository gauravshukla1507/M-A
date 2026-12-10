package api

import (
	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/store"
)

func inheritForTest(d *store.DealData) { agents.InheritLabelsLocked(d) }
