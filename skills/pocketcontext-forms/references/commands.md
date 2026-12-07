# PocketContext Forms Command Reference

- `read dashboard` — workspace summary and forms list
- `read form.get '{"form_id":"..."}'` — form metadata, blocks, stats, recent events
- `read responses.list '{"form_id":"...","include_unfinished":true,"search":"","limit":50,"offset":0}'`
- `read response.get '{"response_id":"..."}'`
- `read events.list '{"form_id":"...","limit":50}'`
- `write form.create '{"title":"...","slug":"...","theme":"paper","blocks":[...]}'`
- `write form.update '{"form_id":"...","title":"...","slug":"...","theme":"...","settings":{"showProgress":true,"allowEmbed":true},"expected_revision":1}'`
- `write form.publish '{"form_id":"..."}'`
- `write form.unpublish '{"form_id":"..."}'`
- `write form.archive '{"form_id":"..."}'` / `form.restore`
- `write block.create '{"form_id":"...","type":"short_text","title":"...","required":true,"options":{...}}'`
- `write block.update '{"block_id":"...","title":"...","description":"...","required":true,"options":{...}}'`
- `write block.reorder '{"form_id":"...","block_ids":["..."]}'`
- `write block.archive '{"block_id":"..."}'`
- `write response.archive '{"response_id":"..."}'` / `response.restore`
- `backup --out FILE` / `restore FILE [--owner-email EMAIL] [--unpublish-all]`
