# Normalize the single chezmoi formula entry after livecheck.
s/\n  end\n  depends_on formula: \[\n      "chezmoi",\n    \]\n/\n  end\n\n  depends_on formula: "chezmoi"\n/
