if command -v starship >/dev/null 2>&1; then
  # Lodge's prompt settings, unless you have your own: a file
  # ~/.config/starship.toml, or a STARSHIP_CONFIG that you set.
  if [ "${STARSHIP_CONFIG:-$HOME/.config/lodge/starship.toml}" = "$HOME/.config/lodge/starship.toml" ]; then
    if [ -e "$HOME/.config/starship.toml" ] || [ ! -r "$HOME/.config/lodge/starship.toml" ]; then
      unset STARSHIP_CONFIG
    else
      export STARSHIP_CONFIG="$HOME/.config/lodge/starship.toml"
    fi
  fi
  eval "$(starship init bash)"
fi
