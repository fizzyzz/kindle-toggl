#!/bin/sh
# Toggl launcher 0.4.3. Use the running worker's command acknowledgements.
umask 077
export PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
base=/mnt/us/toggl-timer
run=/tmp/kindle-toggl
mkdir -p "$run" || exit 1
cd "$run" || exit 1
case "$1" in
    settings) request=settings ;;
    arm) request=arm ;;
    toggle) request=stop ;;
    *) echo 'Unknown action'; exit 1 ;;
esac
report() {
    # Diagnostic codes only. No account data, process output or book titles.
    printf '0.4.3 %s %s\n' "$1" "$2" > "$base/launch-status.txt"
}
ack() {
    i=0
    while [ -f "$1" ] && [ "$i" -lt "$2" ]; do
        sleep 1
        i=$((i+1))
    done
    [ ! -f "$1" ]
}
done_command() {
    report "$request" "$1"
    case "$request" in
        settings) echo 'Opening Toggl Settings...' ;;
        arm) echo 'Open book in 2 min' ;;
        stop) echo 'Toggl OFF' ;;
    esac
    exit 0
}
# The old launcher could lose the worker PID after a second invocation.
# Ask the worker directly, even when the pid or ready file is missing.
if [ -f daemon.lock ]; then
    action=$request
    reload=no
    if [ -f "$base/pair.json" ] || [ ! -f worker-v043 ]; then
        reload=yes
        action=stop
    fi
    : > "$action" || exit 1
    if ack "$action" 3; then
        if [ "$reload" = no ]; then done_command existing; fi
        sleep 1
    fi
    if [ "$action" = stop ]; then rm -f stop; fi
fi
rm -f ready
if [ "$request" != arm ]; then rm -f arm; fi
if [ "$request" != settings ]; then rm -f settings; fi
# Stage commands before starting, so they also work after a reboot.
if [ "$request" != stop ]; then : > "$request"; fi
cp "$base/timer" timer.new && chmod 700 timer.new && mv -f timer.new timer || {
    report "$request" copy-error; echo 'Toggl copy error'; exit 1
}
export GOMAXPROCS=1
./timer </dev/null >startup.log 2>&1 &
worker=$!
printf '%s\n' "$worker" >pid
i=0
while [ ! -s ready ] && [ "$i" -lt 8 ]; do
    if [ "$request" != stop ] && [ ! -f "$request" ]; then done_command acknowledged; fi
    sleep 1
    i=$((i+1))
done
if [ -s ready ]; then
    result=$(cat ready)
    case "$result" in
        'Toggl ON')
            if [ "$request" = stop ]; then report toggle started; echo 'Toggl ON'; exit 0; fi
            if ack "$request" 3; then done_command started; fi ;;
        'Settings storage error'|'Pair on Mac first'|'Cannot save account'|'Remove pair.json')
            report "$request" "$result"; echo "$result"; exit 1 ;;
    esac
fi
if [ "$request" != stop ] && [ ! -f "$request" ]; then done_command delayed; fi
if kill -0 "$worker" 2>/dev/null; then
    code=timeout
else
    wait "$worker"; code="exit-$?"
    if [ -s startup.log ]; then code="$code-log"; fi
fi
report "$request" "$code"
echo "Toggl: $code"
exit 1
