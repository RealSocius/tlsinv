redef Log::default_rotation_interval = {{.Seconds}}sec;
redef Log::default_rotation_dir = "{{.Dir}}";
redef CaptureLoss::watch_interval = {{.Seconds}}sec;

function tlsinv_name(ri: Log::RotationFmtInfo): Log::RotationPath
	{
	return Log::RotationPath($file_basename=fmt("%s.%s", ri$path, strftime("%Y%m%dT%H%M%SZ", ri$open)));
	}
redef Log::rotation_format_func = tlsinv_name;

const tlsinv_keep: set[string] = { {{.Streams}} };

function tlsinv_postprocess(info: Log::RotationInfo): bool
	{
	if ( info$path !in tlsinv_keep )
		return unlink(info$fname);
	return T;
	}
redef Log::default_rotation_postprocessors += { [Log::WRITER_ASCII] = tlsinv_postprocess };
