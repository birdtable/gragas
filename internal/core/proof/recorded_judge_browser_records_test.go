package proof_test

// The records the browser kit wrote of two more made-up pages with nothing wrong, and of the pages beside them with
// faults, byte for byte.
const moreGood = `{"form":1,"kind":"test","id":"local","items":24,"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","began":"2026-12-23T23:04:39.200Z","ended":"2026-12-23T23:05:04.640Z","result":"pass","where":{"host":"local"}}
{"item":"page-state","page":"depot","state":"default"}
{"item":"scroll-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":0}
{"item":"outline-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","headings":2,"skipped":0}
{"item":"status-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","statuses":1,"wordless":0}
{"item":"link-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","links":1,"unsaid_elsewhere":0,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","moved_px":0,"score_thousandths":0}
{"item":"overlay-list","overlays":["rename"]}
{"item":"scroll-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":0}
{"item":"outline-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","headings":2,"skipped":0}
{"item":"status-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","statuses":1,"wordless":0}
{"item":"link-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","links":1,"unsaid_elsewhere":0,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","moved_px":0,"score_thousandths":0}
{"item":"scroll-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":0}
{"item":"outline-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","headings":2,"skipped":0}
{"item":"status-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","statuses":1,"wordless":0}
{"item":"link-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","links":1,"unsaid_elsewhere":0,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","moved_px":0,"score_thousandths":0}
{"item":"scroll-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":0}
{"item":"outline-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","headings":2,"skipped":0}
{"item":"status-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","statuses":1,"wordless":0}
{"item":"link-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","links":1,"unsaid_elsewhere":0,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","moved_px":0,"score_thousandths":0}
{"item":"notice-seen","case":"saved","moved_focus":false,"announced":true,"left_by_itself":true,"kind":"status","advanced_millis":10000}
{"item":"overlay-probe","overlay":"rename","modal":true,"focus_in":true,"tab_stayed":true,"escape_closed":true,"focus_back":true}
`

const moreBad = `{"form":1,"kind":"test","id":"local","items":24,"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","began":"2026-12-23T23:04:39.200Z","ended":"2026-12-23T23:05:04.640Z","result":"pass","where":{"host":"local"}}
{"item":"page-state","page":"depot","state":"default"}
{"item":"scroll-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":1}
{"item":"outline-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","headings":2,"skipped":1}
{"item":"status-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","statuses":1,"wordless":1}
{"item":"link-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","links":1,"unsaid_elsewhere":1,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","moved_px":39,"score_thousandths":15}
{"item":"overlay-list","overlays":["rename"]}
{"item":"scroll-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":1}
{"item":"outline-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","headings":2,"skipped":1}
{"item":"status-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","statuses":1,"wordless":1}
{"item":"link-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","links":1,"unsaid_elsewhere":1,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":320,"theme":"dark","pointer":"fine","moved_px":39,"score_thousandths":15}
{"item":"scroll-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":1}
{"item":"outline-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","headings":2,"skipped":1}
{"item":"status-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","statuses":1,"wordless":1}
{"item":"link-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","links":1,"unsaid_elsewhere":1,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"fine","moved_px":39,"score_thousandths":15}
{"item":"scroll-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","over_px":0,"past_box":0,"bare_scroller":0,"uncounted_table":1}
{"item":"outline-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","headings":2,"skipped":1}
{"item":"status-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","statuses":1,"wordless":1}
{"item":"link-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","links":1,"unsaid_elsewhere":1,"here":0}
{"item":"shift-look","page":"depot","state":"default","width":390,"theme":"dark","pointer":"fine","moved_px":39,"score_thousandths":15}
{"item":"notice-seen","case":"saved","moved_focus":false,"announced":false,"left_by_itself":false,"kind":"status","advanced_millis":10000}
{"item":"overlay-probe","overlay":"rename","modal":false,"focus_in":true,"tab_stayed":false,"escape_closed":false,"focus_back":false}
`

const restGood = `{"form":1,"kind":"test","id":"local","items":26,"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","began":"2026-12-23T23:04:39.200Z","ended":"2026-12-23T23:05:04.640Z","result":"pass","where":{"host":"local"}}
{"item":"page-state","page":"depot","state":"default"}
{"item":"field-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","fields":1,"unlabelled":0,"wrong_type":0,"unlinked_hint":0,"invalid":0,"no_message":0,"no_summary":0,"value_lost":0}
{"item":"handler-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","handlers":5,"unfocusable":0,"keyless":0}
{"item":"control-count","page":"depot","state":"default","controls":6}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"form#signup>button","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"div#card","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#copy","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#delete","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#fail","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#sort","moved_px":0,"resized_px":0}
{"item":"long-text-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","slots":1,"lengthened":1}
{"item":"form-list","forms":["signup"]}
{"item":"action-list","actions":["delete-shelf"]}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"form#signup>button","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"div#card","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#copy","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#delete","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#fail","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#sort","moved_px":0,"resized_px":0}
{"item":"notice-seen","case":"send-fails","moved_focus":false,"announced":true,"left_by_itself":false,"kind":"error","advanced_millis":600000}
{"item":"notice-seen","case":"parcels-moved","moved_focus":false,"announced":true,"left_by_itself":false,"kind":"action","advanced_millis":600000}
{"item":"copy-press","control":"copy-number","clipboard":"works","said":"copied"}
{"item":"copy-press","control":"copy-number","clipboard":"refused","said":"failed"}
{"item":"refused-submit","form":"signup","invalid":1,"focus":"first-invalid"}
{"item":"field-look","page":"depot","state":"refused","width":320,"theme":"light","pointer":"fine","fields":1,"unlabelled":0,"wrong_type":0,"unlinked_hint":0,"invalid":1,"no_message":0,"no_summary":0,"value_lost":0}
{"item":"destructive-action","action":"delete-shelf","reversible":true,"asked":true,"undo":true,"focus":"safe"}
`

const restBad = `{"form":1,"kind":"test","id":"local","items":24,"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","began":"2026-12-23T23:04:39.200Z","ended":"2026-12-23T23:05:04.640Z","result":"pass","where":{"host":"local"}}
{"item":"page-state","page":"depot","state":"default"}
{"item":"field-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","fields":1,"unlabelled":1,"wrong_type":1,"unlinked_hint":1,"invalid":0,"no_message":0,"no_summary":0,"value_lost":0}
{"item":"handler-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","handlers":5,"unfocusable":1,"keyless":1}
{"item":"control-count","page":"depot","state":"default","controls":5}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"form#signup>button","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#copy","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#delete","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#fail","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","control":"button#sort","moved_px":2,"resized_px":4}
{"item":"long-text-look","page":"depot","state":"default","width":320,"theme":"light","pointer":"fine","slots":2,"lengthened":1}
{"item":"form-list","forms":["signup"]}
{"item":"action-list","actions":["delete-shelf"]}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"form#signup>button","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#copy","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#delete","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#fail","moved_px":0,"resized_px":0}
{"item":"press-look","page":"depot","state":"default","width":390,"theme":"light","pointer":"coarse","control":"button#sort","moved_px":2,"resized_px":4}
{"item":"notice-seen","case":"send-fails","moved_focus":false,"announced":true,"left_by_itself":true,"kind":"error","advanced_millis":600000}
{"item":"notice-seen","case":"parcels-moved","moved_focus":false,"announced":true,"left_by_itself":true,"kind":"action","advanced_millis":600000}
{"item":"copy-press","control":"copy-number","clipboard":"works","said":"copied"}
{"item":"copy-press","control":"copy-number","clipboard":"refused","said":"nothing"}
{"item":"refused-submit","form":"signup","invalid":1,"focus":"other"}
{"item":"field-look","page":"depot","state":"refused","width":320,"theme":"light","pointer":"fine","fields":1,"unlabelled":1,"wrong_type":1,"unlinked_hint":1,"invalid":1,"no_message":1,"no_summary":1,"value_lost":1}
{"item":"destructive-action","action":"delete-shelf","reversible":true,"asked":true,"undo":false,"focus":"other"}
`
