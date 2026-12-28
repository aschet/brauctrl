# Braumeister BM20 Network Protocol

Unofficial. This document is not published, endorsed or supported by Speidel Tank- und Behälterbau GmbH. Speidel and Braumeister are names of their respective owners and are used only to identify the product. The description is incomplete and may contain errors; use it at your own risk.

Versions. Braumeister software V1.1.31 ("V1.1.31 Sep 16 2026") and V1.1.27 ("V1.1.27 Sep 12 2018"). The differences are listed in section [11](#11-version-differences); one server can serve both.

Conventions.

- The words must, should and may are used as in RFC 2119. Grammars use ABNF (RFC 5234); %s"…" marks a case-sensitive string (RFC 7405), plain strings in quotes ignore case.
- \r\n is CR LF. X is the field separator of the status payload.
- Numbers are ASCII decimal unless stated. Temperatures are °C unless a unit is named.
- Text is one byte per character (ISO-8859-1), in messages and in replies. Only recipe names contain characters outside of ASCII.
- Receivers treat hexadecimal digits as case-insensitive; the Braumeister writes CRC values in lowercase.

## Contents

- [1. Overview](#1-overview)
  - [1.1 Architecture](#11-architecture)
  - [1.2 Endpoints](#12-endpoints)
  - [1.3 Message Flow](#13-message-flow)
  - [1.4 Minimum Server](#14-minimum-server)
- [2. Transport](#2-transport)
  - [2.1 Name Resolution](#21-name-resolution)
  - [2.2 Request (Braumeister → Server)](#22-request-braumeister--server)
  - [2.3 Reply (Server → Braumeister)](#23-reply-server--braumeister)
- [3. Message Format](#3-message-format)
  - [3.1 Structure](#31-structure)
  - [3.2 Escaping](#32-escaping)
  - [3.3 CRC](#33-crc)
  - [3.4 E-Mail Checksum and E-Mail Address](#34-e-mail-checksum-and-e-mail-address)
  - [3.5 Grammar](#35-grammar)
  - [3.6 Sample Code](#36-sample-code)
- [4. Messages](#4-messages)
  - [4.1 Message Types](#41-message-types)
  - [4.2 Timing](#42-timing)
  - [4.3 Registration](#43-registration)
  - [4.4 Server-Side Registration](#44-server-side-registration)
- [5. Status Payload (bm_stat)](#5-status-payload-bm_stat)
  - [5.1 Fields](#51-fields)
  - [5.2 Field Groups](#52-field-groups)
  - [5.3 Field 13: Key Letters](#53-field-13-key-letters)
  - [5.4 Field 14: Pump and Heater](#54-field-14-pump-and-heater)
  - [5.5 Field 15: Flags](#55-field-15-flags)
  - [5.6 Units](#56-units)
  - [5.7 Parsing](#57-parsing)
- [6. Recipes](#6-recipes)
  - [6.1 Line Format](#61-line-format)
  - [6.2 Reporting Recipes (Braumeister → Server)](#62-reporting-recipes-braumeister--server)
  - [6.3 Writing Recipes (Server → Braumeister)](#63-writing-recipes-server--braumeister)
- [7. Commands](#7-commands)
- [8. Remote Control](#8-remote-control)
  - [8.1 Key Press](#81-key-press)
  - [8.2 Response Time](#82-response-time)
  - [8.3 Key Behavior](#83-key-behavior)
- [9. State Codes](#9-state-codes)
  - [9.1 Ranges](#91-ranges)
  - [9.2 Waiting States](#92-waiting-states)
  - [9.3 Brew Sequence](#93-brew-sequence)
- [10. Update Check](#10-update-check)
- [11. Version Differences](#11-version-differences)
- [12. Example](#12-example)

## 1. Overview

### 1.1 Architecture

In this document, Braumeister means the Braumeister BM20 with its WiFi module, and server means the HTTP server that receives its messages.

```
Braumeister ──WiFi──► router
                       │ DNS: api2.myspeidel.com → server
                       ▼
        server (port 80, plain HTTP)
```

- The Braumeister is the HTTP client. Each message uses one TCP connection: request, reply, close.
- The server cannot initiate a connection. It transmits commands in replies to Braumeister messages, which arrive every few seconds. A key press is the command $k=\<n>; it is delayed until the next Braumeister message (section [4.2](#42-timing)). A reply contains at most one command (section [7](#7-commands)).
- The brew program (state codes 2000–3999) runs on the Braumeister without the server. The server can read the status, read and write recipes (section [6](#6-recipes)) and send key presses (section [8](#8-remote-control)). The four keys below the display are numbered 1–4 from left to right.
- Every status message contains the state code (status field 3) of the current screen or program step (section [9](#9-state-codes)).
- The channel has no TLS, no signature and no credential check. Control of the DNS resolution of the Braumeister gives control of the Braumeister.

### 1.2 Endpoints

Endpoints on the server (the Braumeister is the client; port 80, plain HTTP, one request per connection):

| Method | Host | Path | Request | Reply | Required | Section |
|---|---|---|---|---|---|---|
| POST | api2.myspeidel.com | /braumeister/connect | fixed Basic Authorization header; form body with one message of type bm_stat, rz or code | 200; body Start, optional command line, optional Code, OK, Done | yes | [2](#2-transport), [3](#3-message-format), [4](#4-messages), [7](#7-commands) |
| GET | firmware.myspeidel.com | /version.txt | fixed Basic Authorization header | 200; BrewControl_V0.0.0.hex | yes | [10](#10-update-check) |
| GET | firmware.myspeidel.com | /getfw.php?… | sent only after an update offer | – | no | [10](#10-update-check) |

### 1.3 Message Flow

```
Braumeister                                    server
  │── POST bm_stat ──────────────────────────────►│   status
  │◄── 200  Start [$command] [Code] OK Done ──────│   at most one command
  │── POST bm_stat (nine times) ─────────────────►│   status
  │── POST rz ───────────────────────────────────►│   recipe list
  │◄── 200  Start OK Done ────────────────────────│
  │── GET /version.txt ──────────────────────────►│   to firmware.myspeidel.com; trigger unknown
  │◄── 200  BrewControl_V0.0.0.hex ───────────────│   no update
```

The order of bm_stat and rz messages follows a counter (section [4.2](#42-timing)). A recognized command is followed by an rz message.

### 1.4 Minimum Server

Minimum requirements for a server:

1. Resolve api2.myspeidel.com and firmware.myspeidel.com to the server (section [2.1](#21-name-resolution)).
2. Accept POST /braumeister/connect on port 80 and reply to every request with 200 and the body Start\r\nOK\r\nDone\r\n (section [2.3](#23-reply-server--braumeister)).
3. Add the line Code to the reply when the status of the message has state code 8901 (section [4.3](#43-registration)).
4. Reply to GET /version.txt with BrewControl_V0.0.0.hex (section [10](#10-update-check)). Without a firmware file name in the reply the Braumeister repeats the request about every 33 seconds and sends no status.

Status evaluation, recipes and commands are optional.

## 2. Transport

### 2.1 Name Resolution

The Braumeister resolves two host names through DNS and contains no IP addresses.

| Host | Used for |
|---|---|
| api2.myspeidel.com | POST /braumeister/connect (status, recipes, registration) |
| firmware.myspeidel.com | GET /version.txt and GET /getfw.php?… (update check) |

Both use port 80 and Connection: close. For a local server, both names must resolve to it, through a dedicated DNS server or DNS records in the router.

### 2.2 Request (Braumeister → Server)

```
POST /braumeister/connect HTTP/1.1
Host: api2.myspeidel.com
Authorization: Basic <fixed value>
User-Agent: Mozilla/4.0
Accept: text/plain; text/html,*/*
Connection: close
Content-Type: application/x-www-form-urlencoded
Content-Length: 00123

<body>
```

- Every line ends with \r\n.
- The Authorization value is the same fixed string in every Braumeister. The server does not need to check it.
- Content-Length is written with five digits, zero padded. Version 1.1.31 puts one space after the colon, version 1.1.27 three; the parser must accept both.
- The body ends with ;\<crc>\r\n followed by a space. The server should accept the body with or without that trailing white space.
- Content-Length counts all bytes after the blank line, including the trailing \r\n and the space (version 1.1.31).

### 2.3 Reply (Server → Braumeister)

```
HTTP/1.1 200 OK
Transfer-Encoding: chunked          (or Content-Length)

Start\r\n
[$<command>\r\n]
[Code\r\n]
OK\r\n
Done\r\n
```

- The Braumeister looks for keywords at the start of each line of the reply. It verifies no signature and no further content. The reply format above is valid for both software versions.
- The server must always send OK and Done.
- The server may add one command line (section [7](#7-commands)).
- The server must add the line Code when the status of the request has state code 8901 (section [4.3](#43-registration)). During registration the reply must not contain the word Error.

## 3. Message Format

### 3.1 Structure

```
<type>=<version>;<device-id>;<time>;<payload>;<mail-crc>;<crc>
```

| Part | Content |
|---|---|
| \<type> | bm_stat, rz or code (section [4.1](#41-message-types)) |
| \<version> | software version string, for example V1.1.31 Sep 16 2026 |
| \<device-id> | 8 bytes as 16 hex characters, fixed per Braumeister (8 zero bytes if the Braumeister could not read its ID) |
| \<time> | unsigned decimal number: seconds since 1970-01-01 00:00:00 of the clock set on the Braumeister, counted without time-zone or daylight-saving correction, so it is the local time shown by the Braumeister, as exact as that clock is set |
| \<payload> | status payload (section [5](#5-status-payload-bm_stat)), recipe list (section [6](#6-recipes)) or e-mail address |
| \<mail-crc> | CRC-32 of the e-mail address entered on the Braumeister, 8 hex digits (section [3.4](#34-e-mail-checksum-and-e-mail-address)) |
| \<crc> | CRC-32 of the message (section [3.3](#33-crc)) |

### 3.2 Escaping

After the first =, the characters space, %, &, + and = are encoded as %XX (two hex digits); a space in V1.1.31 Sep 16 2026 is transmitted as %20. CR and LF are not escaped. The server must unescape the complete body before splitting at ; (head and status payload contain no ;; recipe names must not contain one).

### 3.3 CRC

Standard CRC-32 (polynomial 0xEDB88320, initial value 0xFFFFFFFF, final inversion; identical to zlib.crc32). It covers the body from \<type>= up to and including ;\<mail-crc>, that is the escaped text exactly as sent. It is written as 8 lowercase hex digits. Verification by the server is optional.

### 3.4 E-Mail Checksum and E-Mail Address

\<mail-crc> is the CRC-32 (same algorithm) of the e-mail address entered in the Braumeister menu "Enter Mail". A CRC-32 does not anonymize the address: short or common addresses can be recovered by testing candidates.

The e-mail address itself is sent only in the code message, in clear text (escaped as in section [3.2](#32-escaping)). Apart from the Braumeister ID, which every message contains, it is the only personal data in the protocol.

### 3.5 Grammar

```abnf
message      = type "=" esc-head esc-payload ";" mail-crc ";" crc [CRLF SP]
type         = "bm_stat" / "rz" / "code"
head         = version ";" device-id ";" time ";"
version      = %s"V" 1*DIGIT "." 1*DIGIT "." 1*DIGIT SP 3ALPHA SP 1*2DIGIT SP 4DIGIT   ; "V1.1.31 Sep 16 2026"
device-id    = 16HEXDIG
time         = 1*10DIGIT
mail-crc     = 8HEXDIG                       ; CRC-32 of the e-mail address
crc          = 8HEXDIG                       ; CRC-32 over "type=" .. ";" mail-crc
esc-head     = escape(head)                  ; escape(): SP % & + = -> "%" 2HEXDIG
esc-payload  = escape(status / recipes / email)

status       = lang sep clock sep unit sep state sep target sep actual sep step-s sep
               elapsed-s sep rcount sep slot sep rest sep hop sep progress sep
               keys sep outputs sep flags sep zero sep delay-s sep hop-min
sep          = %s"X"                         ; field separator
lang         = DIGIT
clock        = 2DIGIT ":" 2DIGIT
unit         = %s"C" / %s"F"
state        = 1*4DIGIT
target       = ["-"] 1*5DIGIT                ; temperature x 10, "-1000" = none
actual       = [SP] 1*3DIGIT "." DIGIT       ; actual temperature, one decimal
step-s       = 1*5DIGIT
elapsed-s    = 1*5DIGIT
rcount       = 1*2DIGIT
slot         = 1*2DIGIT
rest         = 1*DIGIT
hop          = ["-"] 1*2DIGIT
progress     = 1*4DIGIT                      ; 0..318 or 9999
keys         = 4(%x41-5A / "0")              ; key letters
outputs      = (%s"P" / %s"p" / %s"q") (%s"H" / %s"h" / %s"i")
flags        = ("0" / "1" / "2") ("0" / "1" / "2" / %s"D") ("0" / %s"T" / %s"Z")
zero         = "0"
delay-s      = 1*5DIGIT
hop-min      = 1*5DIGIT

recipes      = rcount *(CRLF recipe-line)
recipe-line  = number 19(sep number) "." name   ; 20 numbers
number       = 1*5DIGIT
name         = 0*15(VCHAR / SP)              ; no CR, LF

email        = *VCHAR                        ; only in "code" messages

reply        = "Start" CRLF [command CRLF] [reg-word CRLF] "OK" CRLF "Done" CRLF
reg-word     = "Code"                        ; only if the state code of the status is 8901
command      = "$" ( "k=" %x31-34
                   / "d=" ( %s"A" / DIGIT )
                   / "rz=" recipe-line
                   / %s"A=" DIGIT
                   / "t=" ["-"] 1*4DIGIT
                   / "z=" DIGIT )
```

Parsing notes:

- Unescape the whole body first (%XX), then split at ;.
- Field 5 of the status payload starts with a space for values below 100.0. After unescaping the field reads " 24.5".
- escape() applies to all text between the first = and the final ;\<mail-crc>. \<mail-crc> and \<crc> are plain hex.

### 3.6 Sample Code

```python
import zlib, urllib.parse

def esc(s):                                     # escape for everything after the first "="
    return ''.join('%%%02X' % ord(c) if c in ' %&+=' else c for c in s)

def build_body(typ, version, dev_id, t, payload, email):
    mail_crc = '%08x' % zlib.crc32(email.encode())
    body = typ + '=' + esc(f'{version};{dev_id};{t};{payload}') + ';' + mail_crc
    return body + ';%08x\r\n ' % zlib.crc32(body.encode())

def parse_body(body):                           # → type, version, id, time, payload, mail_crc, crc
    text = urllib.parse.unquote(body.strip())
    typ, rest = text.split('=', 1)
    p = rest.split(';')
    return typ, p[0], p[1], p[2], ';'.join(p[3:-2]), p[-2], p[-1]
```

Example (device ID and time invented):

```
bm_stat=V1.1.31%20Sep%2016%202026;0123456789ABCDEF;1793383969;0X18:12XCX101X-1000X%2024.5X4800X82X1X0X0X0X0XEMSRXphX000X0X0X0;6d8bd75d;e0b6db30
```

## 4. Messages

### 4.1 Message Types

| Type | Payload | Sent |
|---|---|---|
| bm_stat | status: 19 fields separated by X (section [5](#5-status-payload-bm_stat)) | regular message |
| rz | recipe list: the count, then one line per recipe (section [6](#6-recipes)) | periodically and after a command (section [4.2](#42-timing)) |
| code | the e-mail address entered on the Braumeister (URL-escaped) | only in state code 8910 (section [4.3](#43-registration)) |

### 4.2 Timing

The Braumeister selects the message type with a counter c, which it decrements after each message:

- c is a multiple of 10 (40, 30, 20, 10 or 0): the Braumeister sends rz, otherwise bm_stat.
- Then c := c − 1; if c would become negative, c := 10.
- After every recognized command c := 40.

In steady state the sequence is therefore: rz (c = 10), nine bm_stat (c = 9…1), rz (c = 0), rz (c = 10), nine bm_stat, and so on. After a command the next message is rz, and while c is above 10 the Braumeister does not wait 0.74 s between messages. Measured with V1.1.31: after an accepted $rz line three further rz messages arrived within the next nine messages, followed by the steady sequence. The counter is 0 after power-up, so the first message is rz, the second rz again and the following nine are bm_stat.

| Item | Value |
|---|---|
| Message interval | variable. After a valid reply the Braumeister waits 0.74 s and then advances in steps of 1 s until the WiFi module signals readiness to send, so the interval depends on the module and on the response time of the server |
| Reply deadline | the Braumeister resets the WiFi module if a step of its network sequence does not change for 5 s. The server should reply immediately and close the connection |
| Command latency | a command is delivered with the next reply, after the current message cycle (a few seconds, section [8.2](#82-response-time)) |
| Commands per message | at most one. Writing 10 recipes takes at least 10 messages, and each command also triggers the rz sequence above |

### 4.3 Registration

In normal operation the Braumeister sends bm_stat and rz messages only if a persistent send flag is set. Only a successful registration sets the flag. A Braumeister previously registered with the manufacturer's server keeps it; on a never registered Braumeister it is cleared. Without the flag the Braumeister sends only in the registration menu (state codes 8901 and 8910).

Registration sequence (entry "Register" in the WiFi menu of the Braumeister, shown while it is connected):

| Step | State code | Braumeister sends | Reply must contain | Result |
|---|---|---|---|---|
| 1 | 8901 | bm_stat (status field 3 = 8901) | Code | state code 8902, e-mail entry |
| 2 | 8910 | code with the e-mail address | – | state code 8920 after sending; the Braumeister waits for the reply |
| 3 | 8920 | – | OK | state code 8930: flag set and stored, sending enabled |
| 3 | 8920 | – | Error | state code 8935: flag cleared and stored, sending disabled |

The timeout for each reply is 25 s. Without OK (no reply, no keyword or Error) the Braumeister clears and stores the flag and sends no further messages. The result does not depend on the e-mail address: any reply that contains OK completes the registration. Section [4.4](#44-server-side-registration) describes the server side.

### 4.4 Server-Side Registration

Registration needs no data on the server, only the right keywords in the replies:

```python
def reply_words(msg):
    words = []                                  # OK and Done are always sent
    if msg.type == "bm_stat" and status_state(msg.payload) == 8901:
        words.append("Code")                    # advances the Braumeister to the e-mail entry
    return words                                # never send "Error" here
```

Server actions during a registration:

1. The user starts the registration on the Braumeister. The Braumeister sends bm_stat messages with state code 8901. The server adds the line Code to its replies.
2. The Braumeister shows the e-mail entry (state code 8902). When the user confirms, the Braumeister sends one code message (state code 8910). The server sends the standard reply (Start, OK, Done) without the word Error. It does not need to check or store the e-mail address.
3. The Braumeister reaches state code 8930 and stores the send flag. From then on it sends bm_stat and rz messages in normal operation, also after a restart.

Diagnosis:

| Observation | Cause |
|---|---|
| the Braumeister stays at state code 8901 | the reply did not contain the line Code |
| no messages after the code message | the reply did not contain OK, contained Error or arrived after more than 25 s; the flag was cleared, repeat the registration |
| messages without a previous registration | the flag was set earlier (for example by the manufacturer's server); no registration is needed |

## 5. Status Payload (bm_stat)

19 fields in fixed order, separated by X. Example:

```
0X18:12XCX101X-1000X 24.5X4800X82X1X0X0X0X0XEMSRXphX000X0X0X0
```

### 5.1 Fields

Fields in transmission order:

| # | Name | Type | Range / format | Group |
|---|---|---|---|---|
| 0 | lang | digit | 0…3 | general |
| 1 | clock | string | HH:MM, 24 h | general |
| 2 | unit | char | C or F | general |
| 3 | state | uint | 0…9999 (section [9](#9-state-codes)) | state |
| 4 | target | int | °C × 10 (°F × 10 with unit °F); −1000 = none | temperature |
| 5 | actual | decimal | one decimal, steps of 0.5; may have a leading space | temperature |
| 6 | step-s | uint | seconds | timing |
| 7 | elapsed-s | uint | seconds, 0…32767 | timing |
| 8 | rcount | uint | 0…10 | program position |
| 9 | slot | uint | 0…9 | program position |
| 10 | rest | uint | 0…5 (0 outside state codes 2400…3999) | program position |
| 11 | hop | int | 0…5, −1 = none | program position |
| 12 | progress | uint | 0…318, 9999 = not computed | program position |
| 13 | keys | 4 chars | letters E A M D P S U H R F T or 0 (section [5.3](#53-field-13-key-letters)) | operation |
| 14 | outputs | 2 chars | pump P p q, heater H h i (section [5.4](#54-field-14-pump-and-heater)) | operation |
| 15 | flags | 3 chars | section [5.5](#55-field-15-flags) | operation |
| 16 | zero | digit | always 0 | reserved |
| 17 | delay-s | uint | 0…57600 | timing |
| 18 | hop-min | uint | minutes | timing |

### 5.2 Field Groups

Fields grouped by function:

General:

| # | Name | Meaning |
|---|---|---|
| 0 | lang | Language of the Braumeister's own screen texts, one digit: 0 = German, 1 = English, 2 = French, 3 = Spanish |
| 1 | clock | Clock of the Braumeister, HH:MM |
| 2 | unit | C or F. With F, fields 4 and 5 and the recipe list are in °F (section [5.6](#56-units)) |

State:

| # | Name | Meaning |
|---|---|---|
| 3 | state | State code (section [9](#9-state-codes)). It determines which other fields are valid |

Temperature:

| # | Name | Meaning |
|---|---|---|
| 4 | target | Target temperature × 10; −1000 = no target |
| 5 | actual | Actual temperature, formatted like " 24.5" (steps of 0.5; values below 100 get a leading space) |

Timing of the current step:

| # | Name | Meaning |
|---|---|---|
| 6 | step-s | Duration in seconds of the current rest or boil, already set while heating to it (state codes 2810, 3010). In other states it is 0 or left over from an earlier step |
| 7 | elapsed-s | Seconds counted in the current step. The count goes on across the state codes of a step: in state code 3080 it is the time since the boil started. 0 while no time is counted. It stands still while the window "Automatic stopped" is open. In a rest and in the boil the remaining time is step-s − elapsed-s |
| 17 | delay-s | Seconds until a delayed start (state codes 2120 and 2752, otherwise 0). Set in steps of 1800 s up to 57600 s (16 h), then counted down |
| 18 | hop-min | Minutes to the next hop addition (state codes 3070…3399 while another addition exists, otherwise 0): (step-s − elapsed-s) / 60 minus the hop time of the next addition. At zero the Braumeister enters state code 3075 ("add hops"). A negative difference is sent as an unsigned 16-bit number: 65535 = −1, measured with an addition due at the start of the boil |

Position in the program and in the recipe list:

| # | Name | Meaning |
|---|---|---|
| 8 | rcount | Recipe count as set by the last recipe command (section [7](#7-commands)): 1 after power-up, whatever number of recipes is stored, then the stored number after every accepted $rz and $d. Changes in the recipe menu of the Braumeister do not update it. The number of stored recipes is the first line of the rz payload (section [6.2](#62-reporting-recipes-braumeister--server)) |
| 9 | slot | Recipe slot (position 0…9 in the recipe memory of the Braumeister) of the running program (state codes 2020…3999). In state codes 2000…2019 and 4000…7999 it is the cursor of the recipe list: 0 for the first recipe, up to the recipe count for the entry "New" (measured in the recipe menu, 6010, and in the recipe selection, 2015). In manual mode it keeps the last cursor position. 0 in all other states |
| 10 | rest | Current rest, 0-based (state codes 2400…3999, otherwise 0). Set to 0 at mash-in, +1 after each of the five rest entries, skipped ones included (section [6.3](#63-writing-recipes-server--braumeister)). 5 from the end of mashing on, also during the boil |
| 11 | hop | Next hop addition, 0-based (state codes 2400…3999, otherwise 0). Starts at 0 when boiling begins, +1 after each addition; −1 = no further addition |
| 12 | progress | Progress bar in pixels, 0…318 (display width 320; state codes 2400…3999, otherwise 0) = 319 × elapsed / estimated total time, at most 318. 9999 = not computed yet |

Keys, outputs and display:

| # | Name | Meaning |
|---|---|---|
| 13 | keys | Four key letters, one per key 1–4 (section [5.3](#53-field-13-key-letters)) |
| 14 | outputs | Two letters: pump, heater (section [5.4](#54-field-14-pump-and-heater)) |
| 15 | flags | Three characters: program stopped, kind of notice, highlighted field (section [5.5](#55-field-15-flags)) |

Reserved:

| # | Name | Meaning |
|---|---|---|
| 16 | zero | Always 0 |

### 5.3 Field 13: Key Letters

One letter per key (keys 1–4, left to right), according to the symbol displayed above the key.

| Key | Letter | Label (en) |
|---|---|---|
| 1 | E | Settings |
| 1 | A | Abort |
| 2 | M | Manual |
| 2 | D | Down |
| 2 | P | Pump |
| 3 | S | Brewstart |
| 3 | U | Up |
| 3 | H | Heater |
| 4 | R | Recipe |
| 4 | S | Select / OK (window "Automatic stopped" closed) |
| 4 | F | Continue (window "Automatic stopped" open) |
| 4 | T | Temperature |
| – | 0 | no symbol |

### 5.4 Field 14: Pump and Heater

Two letters: pump, heater. P, H: on. p, h: off, not requested. q, i: off although requested (pump pause, heater control pause).

### 5.5 Field 15: Flags

Three characters:

1. Program stopped: 1 (in some situations 2) while the Braumeister shows the window "Automatic stopped", otherwise 0. While this window is open, the program does not advance and the seconds counter (field 7) stands still. The other notices (mash-in temperature, end of mashing, hop addition, lid) leave this character at 0.
2. Kind of notice: 1 = beep, the Braumeister waits for confirmation (state codes 2500 to 2510, 2900 to 2910, 3075 to 3080, 3400 to 3450); D = remove lid (state code 3010); 2 = "Automatic stopped" window; in state code 3070 a 1 is the signal of a lid notice that has not ended; 0 = none.
3. Highlighted field: T = the target temperature field is highlighted for editing; Z = the time field is highlighted; otherwise 0. Measured: in a rest (state code 2820) and in the boil before the hop countdown (3010) the first press of key 4 sets T without a change of the state code, a second press sets Z. In manual mode the state code changes to 4007 while the target temperature is edited.

Lid notice. It appears in state code 3010 once the actual temperature is within 4 degrees of the boil target (4 °C, with unit °F 4 °F). The brew does not wait for it: heating goes on, and the boil starts as described below. Key 4 ends the notice (3011). Without a key press it also ends by itself, at the earliest once field 7 has counted 60 s, and possibly later. Field 7 starts again at 0 each time the actual temperature rises by 0.3 degrees or falls by 1 degree (°C or °F, the unit of the Braumeister), so the notice stays while the wort keeps heating and cannot end before 60 s without such a change. Below 89 °C (191 °F) field 7 stays 0 in state code 3010, so the notice does not end by itself there. Measured with V1.1.31: the notice appeared at 96 °C with a target of 100 °C, field 7 was 0 below 89 °C, and without a key press the notice ended about 2 min 20 s after it appeared, at 97 °C, 85 to 90 s after the last rise of the actual temperature. A notice that has not ended when the boil starts keeps its signal: kind 1 in state code 3070, until the end of the signal of the first hop addition at the latest. Measured with V1.1.31, with a boil target of 92 °C and state code 3010 beginning at 88 °C, so that the notice appeared together with that state code: a key press at the Braumeister did not end the notice but opened the editor of the target temperature (highlight T). In state code 3070, $k=4 also opened the editor and the signal went on. It ended when the first hop addition was confirmed.

Start of the boil. While the Braumeister heats to the boil (state code 3010), the boil starts (state code 3070) when the actual temperature reaches the target. At 89 °C (with unit °F 191 °F) or above it also starts below the target when the temperature stops rising: when no further temperature step follows within twice a time stored in the Braumeister (60 to 600 s, preset 300 s) plus the duration of the last step. Measured with V1.1.31: with a target of 100 °C the actual temperature stopped at 97 °C, and the boil started 400 s after its last rise. The stored time of this Braumeister was not read.

### 5.6 Units

With unit °F the Braumeister reports temperatures and recipes in °F. °C = (°F − 32) × 5 / 9. The Braumeister expects °C in received commands and recipes (section [6.3](#63-writing-recipes-server--braumeister)).

### 5.7 Parsing

```python
def parse_bm_stat(payload):
    f = payload.split("X")
    if len(f) != 19:
        return None
    return {
        "lang": int(f[0]), "clock": f[1], "unit": f[2], "state": int(f[3]),
        "target": None if f[4] == "-1000" else int(f[4]) / 10,
        "actual": float(f[5]),
        "step_s": int(f[6]), "elapsed_s": int(f[7]),
        "recipes": int(f[8]), "slot": int(f[9]), "rest": int(f[10]),
        "hop": int(f[11]), "progress": int(f[12]),
        "keys": f[13], "pump": f[14][0], "heater": f[14][1],
        "stopped": f[15][0], "kind": f[15][1], "highlight": f[15][2],
        "delay_s": int(f[17]), "hop_min": int(f[18]),
    }
```

Derived values:

| Value | Rule |
|---|---|
| remaining seconds of a rest or of the boil | step-s − elapsed-s |
| program running | state code 2000…3999 |
| manual mode | state code 4000…5999 |
| progress in percent | progress / 318 × 100, unless 9999 |
| program stopped | flags character 1 is not 0 |

## 6. Recipes

### 6.1 Line Format

One line per recipe: 20 numbers separated by X, followed by a dot and the name.

```
<slot>X<mashin>X<t1>X<m1>X<t2>X<m2>X<t3>X<m3>X<t4>X<m4>X<t5>X<m5>X<boilmin>X<boiltemp>X<h1>X<h2>X<h3>X<h4>X<h5>X<h6>.<name>
```

| Number | Meaning |
|---|---|
| slot | 0…9 |
| mashin | mash-in temperature |
| t1 m1 … t5 m5 | five rests: temperature, duration in minutes |
| boilmin, boiltemp | boil time (minutes) and boil temperature |
| h1 … h6 | six hop additions in minutes before the end of the boil, largest first, 0 = unused |
| name | at most 15 characters, ends at CR/LF |

### 6.2 Reporting Recipes (Braumeister → Server)

Payload of an rz message: the recipe count, then each recipe line introduced by \r\n (invented example with two recipes):

```
2\r\n0X45X45X10X63X40X72X30X78X0X78X0X60X100X60X30X5X0X0X0.Pale Ale\r\n1X…
```

The payload is escaped (section [3.2](#32-escaping)); a space in the name is transmitted as %20. Values are in the unit of the Braumeister (°F if status field 2 is F).

### 6.3 Writing Recipes (Server → Braumeister)

The server sends one recipe line per command ($rz=\<line>, section [7](#7-commands)). The Braumeister expects °C and converts to °F if required (°C × 9 / 5 + 32, truncated). Version 1.1.31 validates each line and discards a line that violates a rule, without an error message; version 1.1.27 does not validate. A server should send only lines that pass these checks. The line is in °C with either unit, and so are the limits:

| Rule | Limit |
|---|---|
| Format | 20 numbers (1–5 digits each), 19 × X, then . and the name |
| Slot | 0–9 |
| Mash-in | 0–105 °C |
| Each rest | temperature ≤ 105 °C, duration ≤ 180 min; temperature not lower than the previous rest's |
| Boil time | 1–180 min |
| Boil temperature | 70–105 °C (measured on V1.1.31: a brew with 70 °C completed; 70 and 105 °C were stored and reported unchanged) |
| Hops (6) | each ≤ boil time, non-increasing |
| Name | up to CR/LF, at most 15 bytes |
| Storage | slot < recipe count: overwrite; otherwise append. At most 10 recipes |

Measured on a Braumeister with V1.1.31: ten recipes with five rests and six hops each were stored and reported unchanged, as were the limits in the table (mash-in 0 and 105 °C, boil time 1 and 180 min, boil temperature 70 and 105 °C, hops of 1 and 180 min) and a name of 15 characters. Repeated replacement (the same list twice in a row, a shorter list, another order) always resulted in the transmitted list.

Unused rests: in the default recipe of the Braumeister, an unused fifth rest has the temperature of the previous rest and duration 0 (…X78X0). Unused hops are 0. After a rest with a temperature above 0, version 1.1.31 rejects 0X0 as a placeholder, because the temperature falls.

No minimum applies to the number of rests, a rest temperature or a rest duration, and the name may be empty. A rest with duration 0 or target temperature 0 is skipped in the brew (V1.1.31), so a recipe may have no rest at all.

Measured with V1.1.31: accepted were 0X0 in all five rests, a rest of 105 °C and 180 min, a first rest colder than the mash-in temperature and an empty name. Discarded were 0X0 after a warmer rest, a rest colder than the previous one, a rest of 106 °C and a rest of 181 min. A discarded line leaves the recipe list unchanged, and about 4 s later the Braumeister reconnects, starting with the name resolution of api2.myspeidel.com.

When a recipe is loaded for brewing, the Braumeister applies the limits again (with unit °F: mash-in and rest temperatures 32–221 °F, boil temperature 158–221 °F).

The Braumeister stores the name bytes unchanged up to the first NUL, CR or LF, at most 15 bytes; no character is rejected. Its display uses the character set Windows-1252, so send one byte per character (Ä is 0xC4), not UTF-8. In reported names it escapes space, %, &, + and = (section [3.2](#32-escaping)), but not ;, which corrupts the message structure. Use printable ISO-8859-1 characters without ;. Version 1.1.27 also ends the name at the first dot.

The command $d=A followed by one $rz command per recipe with increasing slot numbers replaces the whole list. Each command is followed by an rz message with the stored list, the only sign that a line was accepted.

## 7. Commands

One command per reply, as a line $\<name>=\<value> between Start and OK. A command whose condition is not met is ignored; the Braumeister reports no error.

| Command | Effect |
|---|---|
| $k=1 … $k=4 | press key 1–4. Only 1–4 are accepted, and only if no other key press is pending (section [8](#8-remote-control)) |
| $d=A | delete all recipes |
| $d=\<0–9> | delete one recipe; the following ones move up (both versions) |
| $rz=\<line> | write a recipe into a slot (section [6.3](#63-writing-recipes-server--braumeister)) |
| $A=\<n> | select recipe n for brewing: only if n < recipe count and state code < 2020; then state code := 2002 with slot n. Both versions |
| $t=\<n> | set the target temperature without any state check; range −50…1050 (°C × 10) or −50…2210 (°F × 10). The heater control follows this value immediately (target ≤ 0 = heater off); the running program overwrites it at the next step |
| $z=\<n> | n = 0…9: set the duration of the current step to n × 3600 s. A step ends when the elapsed seconds (status field 7) reach the duration, so this shortens or lengthens the running step |

## 8. Remote Control

The function of each of the four keys depends on the state code and is indicated in status field 13. The program is controlled by key presses; a recipe can also be selected directly with $A=n (section [7](#7-commands)). Remote control has a high latency (section [8.2](#82-response-time)).

### 8.1 Key Press

| Path | How | Notes |
|---|---|---|
| Server reply | $k=\<1–4> in the reply to any Braumeister message | delayed by the message cycle (section [4.2](#42-timing)) |

Key presses are neither queued nor acknowledged. While a press is pending, the Braumeister discards further presses.

### 8.2 Response Time

Remote control has a high latency: a command waits for the next Braumeister message, each reply carries only one command, and the result appears in a later bm_stat, because the Braumeister sends rz first after a command (section [4.2](#42-timing)).

Measured on a Braumeister with V1.1.31 with the server in the same local network:

| Span | Median | Upper values |
|---|---|---|
| between two Braumeister messages | 1.6 to 1.8 s | 95 % within 1.7 to 5 s, depending on the session |
| from the reply with the command to the next bm_stat (325 commands) | 1.2 s | at most 2.4 s |

A command and its visible result are about 1 to 4 s apart, up to about 7 s in sessions with longer intervals between messages. The span depends on the WiFi module, the network and the response time of the server.

- Each key press requires one message cycle; menu navigation requires one cycle per entry.
- Because presses are not acknowledged and early presses are discarded, a client must confirm each step by the status before it sends the next one.

### 8.3 Key Behavior

Status field 13 indicates the current key functions (section [5.3](#53-field-13-key-letters)); the resulting state code is reported in the next bm_stat message. Keys 2, 3 and 4 act immediately. Not every press takes effect: measured with V1.1.31, three times on a screen that had just appeared or had just been continued, a first $k=4 changed nothing and a second one did. The next status message shows whether a press took effect.

Menu lists: key 2 (Down) moves to the next entry, key 3 (Up) to the previous one, and the list wraps around (measured in the settings list and in the recipe list). The status does not report the marked entry of a list, except the recipe cursor in field 9. Presses of the keys on the Braumeister are not reported.

Key 1 acts in two steps. The first press opens the window "Automatic stopped" (status field 15: characters 1 and 2 are set). While the window is open the program does not advance and the elapsed seconds (field 7) stop counting. Then:

- key 1 aborts: the state code changes to the target of key 1 (normally 3999 = reset program, or 2015 = recipe choice);
- key 4 continues the program.

Continuing during the boil depends on the wort temperature (V1.1.27 and V1.1.31). At 89 °C (with unit °F 191 °F) or above, the boil timer goes on from the elapsed time. Below that temperature, the Braumeister returns to heating, and the boil timer starts again at 0 once the boil temperature is reached. Confirmed hop additions are not requested again. Measured with V1.1.31 at 93 °C: the boil timer stood still while the window was open and went on after key 4.

The first press of key 1 pauses the program also while a value editor (flag T or Z) is open.

In manual mode, key presses switch the heater and the pump (keys P and H).

## 9. State Codes

Status field 3 is the state code of the Braumeister. Every status message contains the current code, including menus and settings, so a server can receive any code. Exception: an unregistered Braumeister sends only in the states 8901 and 8910 (section [4.3](#43-registration)). The tables below list only the codes relevant to a server.

### 9.1 Ranges

| Range | Meaning |
|---|---|
| 0…1999 | start-up and main menu (101; keys E M S R: settings, manual mode, brew start, recipe menu), firmware update dialog (200–250) |
| 2000–3999 | brew program |
| 4000–5999 | manual mode |
| 6000–7999 | recipe menu |
| 8000–9999 | settings |

Codes reported by a Braumeister with V1.1.31 in the settings menu (key letters A D U S on each):

| State code | Screen |
|---|---|
| 8101 | settings list with seven entries: Language, Lighting, Time, Unit, Temp.Adjust(%), Boiling, WiFi |
| 8105 / 8106 | Language |
| 8306 | Lighting |
| 8207 / 8206 | Time |
| 8706 | Unit |
| 8752 | Temp.Adjust(%) |
| 8806 | Boiling |
| 8400 | WiFi |

The recipe menu reports 6010. Manual mode reports 4006 with key letters A P H T, and 4007 with A D U S during editing of the target temperature.

The registration state codes 8901 to 8935 are described in section [4.3](#43-registration).

### 9.2 Waiting States

At these points of a brew the Braumeister waits for a key press, usually with a beep (flags, section [5.5](#55-field-15-flags)). Codes in the same row show the same screen and are equivalent.

The brew goes on without a key press in two cases: the lid notice does not hold it up (section [5.5](#55-field-15-flags)), and the signal of a hop addition ends by itself 60 s after the addition was due (state code 3085, then 3070).

After the program was stopped and continued at one of these points, the Braumeister shows the same screen without a signal and still waits for the key press.

Not every notice on the display is reported: during the notice about the planned pump switch-off near boiling temperature, the flags are 000.

| State codes | Situation |
|---|---|
| 2500, 2510 | Mash-in temperature reached, add the malt |
| 2600, 2610 | Add malt |
| 2700, 2705 | Malt added? Confirm |
| 2900, 2910 | End of mashing, rest finished |
| 2920, 2930 | Remove the malt pipe |
| 2950, 2960 | Start boiling? |
| 3010 | Remove the lid (flags character 2 is D) |
| 3075, 3080 | Add hops |
| 3400, 3450 | Brew finished |
| 3500, 3510 | Whirlpool, cooling, fermentation |

### 9.3 Brew Sequence

A brew program passes through the state codes in the order below. The diagram shows a normal brew; the table lists every code and the key press that ends it. After a key press the server receives the new code in the next bm_stat message. States without a key target (for example 2200 to 2410) end automatically. Such a state is reported only if a message is sent during it; a server must not expect to receive every code.

![State diagram of a brew program](brew-sequence.svg)

| Step | State codes in order | Screen text | Exit |
|---|---|---|---|
| Recipe selection | 2000, 2001, 2002, 2005, then 2015 (waits) | Recipe | keys 2, 3: change slot (2011, 2012, then 2005); key 4: 2020; $A=n: 2002 (section [7](#7-commands)) |
| Start confirmation | 2019, 2020, then 2030 (waits) | Automatic / Water filled in? | key 4: 2200; key 3: 2100, key 2: 2101 (delayed start); key 1: abort |
| Delayed start | 2100, 2101, 2110, 2111; 2120 | Brewstart now / today at / tomorrow at; Begin in h min | key 3: start 30 min later, key 2: 30 min earlier (0 to 16 h); key 4: 2120; in 2120 key 4 starts at once; end of countdown: 2200 |
| Pump ventilation | 2200, 2201, 2202 … 2309, 2310 | Pump ventilation | automatic: 2400 after the pump pause |
| Heating | 2400, 2401, 2410 | Heating | automatic: 2500 at mash-in temperature |
| Mash-in temperature reached | 2500, 2501, then 2510 (waits) | Mashing / is achieved | key 4: 2600 |
| Add malt | 2600, 2601, then 2610 (waits) | Mashing / Fill in malt! | key 4: 2700 |
| Malt added | 2700, 2701, then 2705 (waits) | Mashing / Malt filled in? | key 4: 2710, then 2800; key 3: 2750, key 2: 2751 (delayed start after adding the malt: 2750 to 2760 with the same keys; key 4: 2752; in 2752 key 4 or the end of the countdown: 2710) |
| Rests | 2800, 2801; 2810; 2820; 2850. One pass per rest (up to five), then 2900 | Step | 2810: heating to rest temperature; 2820: rest timer; 2850: next rest or end of mashing. Key 4 in 2800: duration editor (2822; key 3: 2825 = +60 s, key 2: 2826 = −60 s; key 4: 2828, editor closed) |
| End of mashing | 2900, 2901, then 2910 (waits) | End of mashing | key 4: 2920 |
| Malt pipe | 2920, then 2930 (waits) | Remove malt pipe! | key 4: 2950 |
| Start of the boil | 2950, then 2960 (waits) | Start boiling? | key 4: 3000 |
| Boiling | 3000, 3001; 3010 (lid); 3070; 3075 (hops); 3085. After 3085 the sequence returns to 3070 | Boiling; Remove lid; Hop additions in … min; Add hops | key 4 in 3010: confirm lid notice (3011). 3070: countdown to each hop addition, then 3075; key 4: confirm (3085), back to 3070. End of boil time: 3400. Key 4 during the boil: editor for target temperature (3040), then boil time (3050); key 3 raises and key 2 lowers the value (3021, 3022 and 3031, 3032); key 4: step back (3060, 3040) |
| Brewing completed | 3400, 3401, then 3450 (waits) | Brewing completed | key 1 or 4: 3500 |
| Whirlpool and cooling | 3500, 3501, then 3510 (waits) | Now whirlpool / then cool / and ferment… | key 4: 3600 |
| End | 3600, 3601, then 3610 (waits) | Cheers! | key 4: 3999 |
| Reset | 3999 | none | automatic: program reset, heater and pump off |

An abort (key 1 twice, section [8.3](#83-key-behavior)) sets the key 1 target of the current state, normally 3999 or 2015.

Manual mode (state codes 4000 to 4030) starts from the main menu with key 2:

| State codes | Meaning |
|---|---|
| 4000, 4001 | display of the manual mode screen |
| 4002 | display of the key row |
| 4006 | waiting for a key |
| 4010 | temperature editor opens (field T highlighted) |
| 4007 | editing of the target temperature |
| 4011 | change of the target temperature |
| 4012, 4020 | heater switching |
| 4030 | pump switching |

## 10. Update Check

The Braumeister requests GET /version.txt HTTP/1.1 from firmware.myspeidel.com. The headers match section [2.2](#22-request-braumeister--server) except Accept: text/html; application/octet-stream,\*/\* and a different fixed Authorization value. While waiting, the Braumeister displays "looking for new firmware". It expects the file name of the newest firmware, BrewControl_V<version>.hex, and compares that version with its own.

The Braumeister offers an update only if the named version is newer than its own. With an equal or older version it continues with its normal messages. V1.1.31 compares the numbers of the version, V1.1.27 compares the two version strings as text.

The server should therefore reply with HTTP 200 and BrewControl_V0.0.0.hex. This is older than every firmware, so the server does not need to know the version of the Braumeister, which it has not yet reported at this point after a start. The Braumeister then sends no GET /getfw.php?… request.

Observed on a Braumeister with V1.1.31: after a reply with the text no update, or with an empty body, the Braumeister repeated the request about every 33 seconds, sent no status and remained at "looking for new firmware". After a reply naming its own version, BrewControl_V1.1.31.hex, it sent the first status message about two seconds later. After BrewControl_V0.0.0.hex it sent its first status message about a second later.

## 11. Version Differences

Differences of V1.1.27 from V1.1.31. All other behavior is identical, including the status payload, the commands and the state code ranges with their limits and screen texts.

| Area | V1.1.31 | V1.1.27 |
|---|---|---|
| $rz validation | strict, silent (section [6.3](#63-writing-recipes-server--braumeister)) | none |
| Content-Length header of the request | one space after the colon | three spaces |
| Key targets of state codes | as in this document | different in 9 state code ranges |
| Version comparison in the update check | number by number (section [10](#10-update-check)) | as text |

## 12. Example

```
Braumeister → server
  POST /braumeister/connect HTTP/1.1
  Host: api2.myspeidel.com
  Authorization: Basic <fixed value>
  User-Agent: Mozilla/4.0
  Accept: text/plain; text/html,*/*
  Connection: close
  Content-Type: application/x-www-form-urlencoded
  Content-Length: 00146

  bm_stat=V1.1.31%20Sep%2016%202026;0123456789ABCDEF;1793383969;0X18:12XCX101X-1000X%2024.5X4800X82X1X0X0X0X0XEMSRXphX000X0X0X0;6d8bd75d;e0b6db30

Server → Braumeister (press key 3)
  HTTP/1.1 200 OK
  Transfer-Encoding: chunked

  Start
  $k=3
  OK
  Done

Braumeister → server: rz=… (recipe list), then bm_stat=…
```
