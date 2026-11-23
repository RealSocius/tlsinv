# remote.sh holds every command tlsinv runs on a server. Go prepends the
# variables and appends the calls; the script is POSIX sh, since ssh runs it
# with sh -c.
#
# Variables:
#   runs: the runs directory on the server.
#   install_directory, binary: where tlsinv and its DuckDB CLI live.
#   workers: pcaps processed at once; empty means all cores.
#   run_pattern, raw, checksums, recording_marker: the run layout.
#   sensor_image, verify_image: the Docker images tlsinv builds.

# as_root runs a command as root with the runs directory set, so every
# remote tlsinv call sees the same runs.
as_root() {
	[ -n "$workers" ] && set -- TLSINV_WORKERS="$workers" "$@"
	sudo -n env TLSINV_RUNS="$runs" PATH="$install_directory:/usr/sbin:/usr/bin:/sbin:/bin" "$@"
}

# receive_file writes stdin to the file $1.
receive_file() {
	cat > "$1"
}

# install_tlsinv installs the binary staged at $1 and creates the runs
# directory.
install_tlsinv() {
	sudo -n install -D -m 755 "$1" "$binary" && rm "$1" && sudo -n mkdir -p "$runs"
}

tlsinv_version() {
	"$binary" version
}

duckdb_version() {
	"$install_directory/duckdb" --version
}

# install_duckdb installs the DuckDB CLI staged at $1.
install_duckdb() {
	sudo -n install -m 755 "$1" "$install_directory/duckdb" && rm "$1"
}

sensor_image_present() {
	sudo -n docker image inspect "$sensor_image" >/dev/null 2>&1
}

build_sensor_image() {
	sudo -n "$binary" build
}

# stop_running_capture stops the sensor unless its status is $1, the status
# of a stopped sensor; it never fails.
stop_running_capture() {
	capture_status 2>/dev/null | grep -qv "^$1\$" && stop_capture
	true
}

# uninstall removes the images and binaries; the runs stay.
uninstall() {
	sudo -n docker rmi -f "$sensor_image" "$verify_image" >/dev/null 2>&1
	sudo -n rm -rf "$install_directory"
}

# start_capture passes its arguments to tlsinv capture start.
start_capture() {
	as_root "$binary" capture start "$@"
}

stop_capture() {
	sudo -n "$binary" capture stop
}

capture_status() {
	sudo -n "$binary" capture status
}

# run_check runs the check $2.. in a subshell and prints @@<$1>, its output,
# an empty line and @@rc <exit code>.
run_check() {
	index=$1
	shift
	echo "@@$index"
	( "$@" ) 2>&1
	exit_code=$?
	echo
	echo "@@rc $exit_code"
}

check_reachable() {
	hostname
	uname -m
}

check_sudo() {
	sudo -n true && echo yes
}

# check_disk reports the free space where the runs are or will be.
check_disk() {
	existing=$runs
	while [ ! -e "$existing" ]; do existing=$(dirname "$existing"); done
	df -h "$existing" | tail -1 | awk '{print $4 " free of " $2 " at " $6}'
}

check_interface() {
	ip -br link show "$1"
}

# check_network passes when exactly one bridge network matches the pattern
# $1.
check_network() {
	sudo -n docker network ls --filter driver=bridge --format '{{.Name}}' |
		while read -r network; do
			case $network in $1) echo $network ;; esac
		done |
		awk '{print} END {exit NR != 1}'
}

check_bpftrace() {
	bpftrace --version
}

check_tcpdump() {
	tcpdump --version 2>&1 | head -1
}

check_systemd_run() {
	systemd-run --version | head -1
}

check_docker() {
	sudo -n docker info --format '{{.ServerVersion}}'
}

check_internet() {
	curl -sS -m 8 -o /dev/null -w '%{http_code}' https://registry-1.docker.io/v2/
}

check_sensor_image() {
	sudo -n docker image inspect "$sensor_image" --format '{{.Id}}'
}

# seal_completed seals the finished pcaps of every run with raw data. A
# missing runs directory has nothing to seal.
seal_completed() {
	cd "$runs" || return 0
	for run_directory in $run_pattern; do
		[ -d "$run_directory/$raw" ] || continue
		as_root "$binary" run seal-completed "$PWD/$run_directory" >/dev/null || exit 1
	done
	true
}

# sealed_files prints RUN <run> recording|done per run with checksums, then
# FILE <path> per file they cover.
sealed_files() {
	cd "$runs" || return 0
	for run_directory in $run_pattern; do
		[ -f "$run_directory/$checksums" ] || continue
		if [ -f "$run_directory/$recording_marker" ]; then echo "RUN $run_directory recording"; else echo "RUN $run_directory done"; fi
		awk '{print "FILE " $2}' "$run_directory/$checksums"
	done
	true
}

# present_files lists every run file on the server as run/path.
present_files() {
	sudo -n mkdir -p "$runs" && cd "$runs" && find . -mindepth 2 -type f | sed 's|^\./||'
}

read_as_root() {
	sudo -n cat "$1"
}

# write_copy writes stdin to the file $2 in the directory $1, read-only and
# under a temporary name until complete.
write_copy() {
	sudo -n mkdir -p "$1" && sudo -n tee "$2.tmp" >/dev/null && sudo -n chmod 444 "$2.tmp" && sudo -n mv -f "$2.tmp" "$2"
}

mark_recording() {
	sudo -n touch "$1"
}

unmark_recording() {
	sudo -n rm -f "$1"
}

verify_checksums() {
	cd "$1" && sudo -n sha256sum -c --quiet "$checksums"
}

# run_step runs the tlsinv command given by the arguments.
run_step() {
	as_root "$binary" "$@"
}

# process_all processes every run with pcaps or records and prints
# <run>: <last line of its error> per failed run. A run without either (an
# aborted start) has nothing to process.
process_all() {
	cd "$runs" && failed=0
	for run_directory in $run_pattern/; do
		[ -n "$(find "$run_directory/$raw" \( -name '*.pcap' -o -name '*.log.gz' \) 2>/dev/null | head -1)" ] || continue
		as_root "$binary" process "$PWD/$run_directory" >/dev/null 2>/tmp/tlsinv-process.err || {
			failed=1
			echo "${run_directory%/}: $(tail -1 /tmp/tlsinv-process.err)"
		}
	done
	exit $failed
}

# send_cached prints, per run file matching one of the paths given, a line
# "<size> <path>" followed by exactly that many bytes. GNU tar would do, but
# fails with ENOSYS on some files under newer kernels where stat and cat do
# not.
send_cached() {
	cd "$runs" || return
	separator=
	for cached in "$@"; do
		shift
		set -- "$@" $separator -path "./*/$cached"
		separator=-o
	done
	files=$(find . -mindepth 2 -maxdepth 3 \( "$@" \) -type f) || return
	printf '%s\n' "$files" | while read -r file; do
		[ -n "$file" ] || continue
		echo "$(stat -c %s "$file") $file"
		cat "$file"
	done
}

# pcap_counts prints "<run> <pcaps>" per run.
pcap_counts() {
	cd "$runs" || return
	for run_directory in $run_pattern/; do
		echo "${run_directory%/} $(find "$run_directory/$raw" -name '*.pcap' 2>/dev/null | wc -l)"
	done
}
