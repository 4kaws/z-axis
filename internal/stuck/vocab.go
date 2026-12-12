package stuck

import "strings"

// general holds words that say nothing about a particular project even when
// its code uses them: language keywords, common programming terms and
// everyday English. A search phrasing may use them even if the code has a
// variable of the same name ("cache", "result"). Domain words ("invoice",
// "patient") are deliberately left out: when a phrasing borrows one from
// the code, it stays on the computer.
var general = wordSet(`
a about above access accumulate accumulator across action add added adding address after again against
algorithm alias align all allocate allocation allow already also alternative always amount an and angle
annotation another answer any api app append apply argument arguments args argv arithmetic array arrays
arrow as ascending ask assert assertion assign assignment async asynchronous at atomic attribute attributes
auth authentication automatic available average avoid await back background backtrack backtracking bad
base base64 basic batch be because before begin behavior best better between big bigint binary bind bit
bits bitwise block blocking body bool boolean both bottom bound bounds box bracket branch break browser
bubble buffer buffered bug build builder builtin built-in but button by byte bytes cache cached caching
calculate calculation call callback called calling can cancel capacity capture case cast catch cause
change channel char character characters chars check child children choose chunk chunks class classes
clean clear click client clone close closure code collect collection collections color column columns
combine command comment common compare comparison compile compiler complete complex component compose
composition compute computed computation concat concatenate concurrency concurrent condition conditional
config configuration connect connection console const constant constants constructor consume contains
content context continue control convert converting copy core correct correctly count counter counting
create creating csv current cursor custom cycle daemon data database dataclass dataframe date datetime
day deadlock debug decimal declare decode decorator deep deepcopy default defaultdict define definition
del delay delete deletion depth deque descending deserialize design destructure detect dict dictionary
dictionaries difference digit digits directory disable display distinct divide division do document
does doesn't done double down download drop duplicate duplicates during dynamic dynamically each early
edge efficient efficiently element elements else empty enable encode encoding end endpoint entries entry
enum enumerate environment eof equal equality equals error errors escape evaluate even event events every
example exception exceptions exclude exec execute exists exit expand expect expected exponential export
expression extend extension extract factorial factory fail failed false fast faster fetch field fields
fifo file filename files fill filter final finally find first fix fixed flag flat flatten float floor
flow flush fold folder following font for foreach form format formatting found frame free frequency from
front full func function functional functions future game garbage general generate generator generic
generics get getter given global go goroutine graph greater group grouping guard handle handler handling
hash hashmap hashing head header headers heap height hello help helper hex hidden hierarchy high hook
hooks host hour how html http https id identity if ignore image immutable implement implementation import
in include increment index indexing infinite inherit inheritance init initial initialize inline inner
input insert inside instance instead int integer integers interface internal interval into invalid
iterate iteration iterative iteratively iterator item items iter join js json just key keys keyword
kill kwargs label lambda language large last later layout lazy leaf left len length less let level
library lifetime like limit line linear lines link linked list listen listener lists literal load loader
loading local lock log logging logic long lookup loop loops low lower lowercase lru main make manage
manual many map mapping maps match matching math matrix max maximum mean measure memo memoization
memoize memoized memory merge message method methods middleware min minimum minute missing mock mode
model module modulo month more most move multiple multiply mutable mutex mutation n name named names
native nested network never new next nil no node nodes non none not nothing notify null number numbers
numeric object objects of off offset ok old on once one only open operation operator optimal optimize
optimized option optional options or order ordered other out outer output over overflow override pad
padding page pagination pair pairs parallel param parameter parameters params parent parse parser
parsing part partial pass password path pattern percent performance permutation permutations persist
pipe pixel place plot pointer pointers pool pop position post power precision prefix prepend previous
prime primes print printing priority private process processing product program progress promise
prompt properly property props protected protocol prototype proxy public pure push put query queue
quick quickly quote random range rate raw re read reader reading real recursion recursive recursively
reduce ref refactor reference regex regexp register regular reject release reload remainder remove
removing rename render repeat repeated replace request requests require required reset resize resolve
resource response rest result results retry return returns reuse reverse right root round route router
routing row rows run running runtime safe safely same sample save scan scope screen script search
second select self send separate sequence serial serialize server service session set setter settings
setup shallow shape share shared shift short should show side sign signal simple single size skip
slice slices slow small socket sort sorted sorting source space speed split sql square stack standard
start state statement static stats status std stdin stdout step stop storage store stream string
strings strip struct structure style sub subclass subprocess substring subtract suffix sum super
support swap switch symbol sync synchronous syntax system table tail target task template temp
temporary test testing text than that the then thread threads throw time timeout timer timestamp
to token tokens too top total trait transform transpose traversal traverse tree trim true try tuple
tuples type typed types typing ui undefined unicode union unique unit unix unknown unpack until up
update upload upper uppercase url use used user using utf utf-8 util utils valid validate validation
value values var variable variables vector version view void wait walk want warning way web week
when where while whitespace width window with without word words work worker workers wrap wrapper
write writer writing xml year yield zero zip
`)

func wordSet(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}
