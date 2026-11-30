local json = require("lunar.json")
local c = require("lib.check")

assert(json.decode('"plain"') == "plain")
assert(json.decode('""') == "")
assert(json.decode([["\"\\\/\b\f\n\r\t"]]) == "\"\\/\b\f\n\r\t")
assert(json.decode([["\u0041\u00e9\u20ac"]]) == "A\u{e9}\u{20ac}")
assert(json.decode([["\ud83d\ude00"]]) == "\u{1F600}", "a surrogate pair is one code point")
assert(json.decode('"caf\xc3\xa9"') == "caf\xc3\xa9", "raw UTF-8 passes")
assert(json.decode('"\xf0\x9f\x98\x80"') == "\u{1F600}")

c.decodeFails("invalid-unicode", [["\ud83d"]])
c.decodeFails("invalid-unicode", [["\ud83dx"]])
c.decodeFails("invalid-unicode", [["\ude00"]])
c.decodeFails("invalid-unicode", [["\ud83dA"]])
c.decodeFails("invalid-escape", [["\x41"]])
c.decodeFails("invalid-escape", [["\u12"]])
c.decodeFails("invalid-escape", [["\uZZZZ"]])
c.decodeFails("control-char", '"a\tb"')
c.decodeFails("control-char", '"a\nb"')
c.decodeFails("control-char", '"\1"')
c.decodeFails("unterminated-string", '"abc')
c.decodeFails("unterminated-string", '"abc\\"')
c.decodeFails("invalid-utf8", '"\xff"')
c.decodeFails("invalid-utf8", '"\xc0\xaf"', nil)           -- overlong
c.decodeFails("invalid-utf8", '"\xed\xa0\x80"')            -- a surrogate, UTF-8 encoded
c.decodeFails("invalid-utf8", '"\xf4\x90\x80\x80"')        -- past U+10FFFF
c.decodeFails("invalid-utf8", '"\xe2\x82"')                 -- cut short
