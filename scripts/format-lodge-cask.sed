# Match only the two formula entries after livecheck; keep both names.
s/\n  end\n  depends_on formula: \[\n      \("[^"\n]*",\)\n      \("[^"\n]*",\)\n    \]\n/\n  end\n\n  depends_on formula: [\n    \1\n    \2\n  ]\n/
