# UI preview

Runs the real frontend (`cmd/nitro-app/frontend`) in a browser, with no hardware and no Wails.

    # from the repo root, any static server
    npx serve .            # or: python -m http.server 8080
    # open /docs/preview/index.html#overview

`mock.js` stands in for the Wails bridge and replays `trace.json`, about five minutes of real readings from an
Acer Nitro ANV15-51 (AcerAgentService packet 10, plus read-only packet 20 and Windows battery reads). The firmware
reports a frozen 25 °C CPU temperature, so `cpu_temp_valid` is false in the recording, and the dGPU slept the
whole time. The replay runs backwards and forwards through the trace so the charts never jump.

Switches for layouts the recording did not cover (these change the replayed numbers, so they are synthetic):
`?cpu=sim`, `?gpu=awake`, `?bat=discharge`, `?mode=curve|smart|custom|max|auto`, `?events=sample`, `?theme=light`.
Screenshots in `shots/` marked `sim` use them.
