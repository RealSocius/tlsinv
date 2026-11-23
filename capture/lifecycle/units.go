package lifecycle

const (
	nativeUnit     = "tlsinv-capture"
	oracleUnit     = "tlsinv-oracle"
	refreshUnit    = "tlsinv-refresh"
	refreshTimer   = refreshUnit + ".timer"
	refreshService = refreshUnit + ".service"
)
