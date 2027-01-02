if [[ $- == *i* ]] && \builtin type -P lodge >/dev/null; then
  # Read the live Readline maps only when someone asks for the guide. The
  # command cannot see the parent's keys or shell functions on its own.
  __lodge_guide_context() {
    \builtin local map=emacs facts= keys=
    if [[ -o vi ]]; then map=vi-insert; fi
    if [[ -o emacs || -o vi ]]; then
      if keys=$(\builtin bind -m "$map" -X 2>/dev/null); then
        keys=$'\n'"$keys"$'\n'
        # Normalize both forms of bind -X output.
        keys=${keys//\": \"/\" \"}
        if [[ $map == emacs && $keys == *$'\n"\\eh" "__lodge_guide_at_prompt"\n'* ]]; then
          facts+=' guide-key'
        fi
        if [[ $keys == *$'\n"\\C-t" "fzf-file-widget"\n'* ]] &&
            \builtin declare -F fzf-file-widget >/dev/null; then
          facts+=' fzf-files'
        fi
        if [[ $keys == *$'\n"\\C-r" "__fzf_history__"\n'* ]] &&
            \builtin declare -F __fzf_history__ >/dev/null; then
          facts+=' fzf-history'
        elif \builtin declare -F __atuin_widget_run >/dev/null; then
          \builtin local macros widget=1 mode=0
          if [[ $map == vi-insert ]]; then widget=2 mode=1; fi
          macros=$(\builtin bind -m "$map" -s 2>/dev/null) || macros=
          if [[ $keys == *$'\n"\\C-x\\C-_A'"$widget"$'\\C-g" "__atuin_widget_run '"$mode"$'"\n'* &&
                $'\n'"$macros"$'\n' == *$'\n"\\C-r": "\\C-x\\C-_A'"$widget"$'\\C-g\\C-x\\C-_A0\\C-g"\n'* &&
                $'\n'"$macros"$'\n' == *$'\n"\\C-x\\C-_A0\\C-g": ""\n'* ]]; then
            facts+=' atuin-history'
          fi
        fi
      fi
    fi
    if [[ -n ${ATUIN_SESSION-} ]]; then
      facts+=' atuin-session'
    fi
    if [[ $(\builtin type -t z) == function && $(\builtin declare -f z) == *'__zoxide_z "$@"'* ]] &&
        \builtin declare -F __zoxide_z >/dev/null; then
      facts+=' zoxide-z'
    fi
    if [[ $(\builtin type -t zi) == function && $(\builtin declare -f zi) == *'__zoxide_zi "$@"'* ]] &&
        \builtin declare -F __zoxide_zi >/dev/null && \builtin type -P fzf >/dev/null; then
      facts+=' zoxide-zi'
    fi
    \builtin printf '%s' "$facts"
  }

  __lodge_guide_at_prompt() {
    if \builtin type -P lodge >/dev/null; then
      \builtin printf '\n'
      LODGE_GUIDE_BASH=$(__lodge_guide_context) \builtin command lodge guide
    fi
  }

  __lodge_bind_guide() {
    \builtin local bindings
    # Keep any Readline function, macro, shell command or longer sequence
    # starting with Alt+H. An unreadable keymap is not known to be free.
    bindings=$(\builtin bind -m emacs -p && \builtin bind -m emacs -s && \builtin bind -m emacs -X) 2>/dev/null || return 0
    if [[ $'\n'"$bindings" != *$'\n"\\eh'* ]]; then
      \builtin bind -m emacs -x '"\eh":__lodge_guide_at_prompt'
    fi
  }

  # Alt+H sends Escape followed by h. In vi mode those keys leave insert
  # mode and move left. With no line editing there is nothing to bind.
  if [[ -o emacs ]]; then __lodge_bind_guide; fi
  \builtin unset -f __lodge_bind_guide
  # Never replace a person's function or alias. This only supplies context
  # for an ordinary invocation of guide; other calls pass straight through.
  if [[ $(\builtin type -t lodge) == file ]]; then
    function lodge {
      if [[ ${1-} == guide ]]; then
        LODGE_GUIDE_BASH=$(__lodge_guide_context) \builtin command lodge "$@"
      else
        \builtin command lodge "$@"
      fi
    }
  fi
fi
