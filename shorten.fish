#!/usr/bin/env fish

set original (wl-paste -t text/plain)

if [ -z $original ]
	notify-send -a shorten -u normal "Clipboard is empty"
	exit 1
end

if [ -z $SHORTURL_WORD ]
	set SHORTURL_WORD (cat ~/.shorturl)
end

if [ -z $SHORTURL_WORD ]
	nofity-send -a shorten -u critical "No secret word. Set the SHORTURL_WORD environment variable or create ~/.shorturl"
	exit 1
end

echo $original | grep -oP '^\w+://.*$'

if [ $status -eq 0 ]
	echo original: $original
else
	echo not a URL
	notify-send -a shorten -u normal "Clipboard does not contain a URL"
	exit 2
end

set resp (curl -s -H 'accept:application/json' --get --data-urlencode "secret="$SHORTURL_WORD --data-urlencode "target="$original https://link.example.com/new)

if [ $status -ne 0 ]
	echo error from curl
	echo $resp
	notify-send -a shorten -u critical "curl error"
	exit 3
end

set short (echo "$resp" | jq -r .short)

if [ $status -ne 0 ]
	echo error from jq
	echo $resp
	notify-send -a shorten -u critical "could not parse response"
	exit 4
end

if [ $short = "null" ]
	echo parsed null from jq
	echo $resp
	notify-send -a shorten -u critical "invalid response"
	exit 5
end

echo $short
echo -n $short | wl-copy
notify-send -a shorten -e -u normal "new url: "$short
