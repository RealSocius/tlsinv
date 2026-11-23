# remote_logs.sh lists the live ssl.log of every recording run as "path size".
#
# Arguments:
#   $1: runs directory.
#   $2: pattern of a run directory.
#   $3: marker file of a recording run.
#   $4: live directory of a site run.
#   $5: pattern of the live directories of a shared run, one per sensor.
#
# Paths are relative to the runs directory; a missing one lists nothing.
runs_directory=$1
run_pattern=$2
recording_marker=$3
site_live_directory=$4
shared_live_pattern=$5

list_recording_runs() {
	for run in $run_pattern; do
		[ -f "$run/$recording_marker" ] || continue
		list_live_logs "$run"
	done
}

list_live_logs() {
	for log in "$1"/$site_live_directory/ssl.log "$1"/$shared_live_pattern/ssl.log; do
		[ -f "$log" ] && printf '%s %s\n' "$log" "$(stat -c %s "$log")"
	done
}

cd "$runs_directory" && list_recording_runs
true
