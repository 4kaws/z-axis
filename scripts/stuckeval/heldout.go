package main

// heldout are cases kept apart while "I'm stuck here" was tuned on
// cases: written, with what fits decided, before any change was tried, and
// run only to measure the result. Run them with -set heldout.
var heldout = []evalCase{
	{
		Name: "py-csv-columns", Lang: "python", Question: "use the column names instead of row[0]",
		Code: `import csv

def load_people(path):
    people = []
    with open(path, newline="") as f:
        for row in csv.reader(f):
            name = row[0]‸
            people.append(name)
    return people
`,
		Good: `DictReader`,
	},
	{
		Name: "py-command-output", Lang: "python", Question: "I need what the command prints, not just to run it",
		Code: `import os

def current_branch():
    os.system("git rev-parse --abbrev-ref HEAD")‸
    return None
`,
		Good: `check_output|capture_output|stdout\s*=\s*subprocess\.PIPE|\.communicate\(`,
	},
	{
		Name: "js-copy-object", Lang: "javascript", Question: "changing the copy also changes the original",
		Code: `const defaults = { theme: { color: "blue" }, sizes: [1, 2] };

function makeSettings(color) {
  const settings = defaults;‸
  settings.theme.color = color;
  return settings;
}
`,
		Good: `structuredClone|JSON\.parse\(\s*JSON\.stringify|cloneDeep`,
	},
	{
		Name: "ts-group-orders", Lang: "typescript", Question: "put them in groups by customer",
		Code: `interface Order {
  customer: string;
  total: number;
}

function byCustomer(orders: Order[]): Record<string, Order[]> {
  ‸
  return {};
}
`,
		Good: `\.reduce\(|groupBy|\?\?=`,
	},
	{
		Name: "go-env-default", Lang: "go", Question: "use 8080 when it isn't set",
		Code: `package main

import (
	"net/http"
	"os"
)

func port() string {
	return os.Getenv("PORT")‸
}

func main() {
	http.ListenAndServe(":"+port(), nil)
}
`,
		Good: `LookupEnv|==\s*""`,
	},
	{
		Name: "java-filter-list", Lang: "java", Question: "can I do this with streams",
		Code: `import java.util.ArrayList;
import java.util.List;

public class Names {
    static List<String> startingWithA(List<String> names) {
        List<String> out = new ArrayList<>();
        for (String n : names) {
            if (n.startsWith("A")) {
                out.add(n);
            }
        }‸
        return out;
    }
}
`,
		Good: `\.stream\(\)[\s\S]*\.filter\(`,
	},
	{
		Name: "rust-parse-number", Lang: "rust", Question: "turn the text into a number and handle bad input",
		Code: `use std::io;

fn read_age() -> u32 {
    let mut input = String::new();
    io::stdin().read_line(&mut input).unwrap();
    ‸
    0
}
`,
		Good: `\.parse(::<\w+>)?\(\)`,
	},
	{
		Name: "cs-json-settings", Lang: "csharp", Question: "turn the text into a Settings object",
		Code: `using System.IO;

class Settings
{
    public string Theme { get; set; }
    public int FontSize { get; set; }
}

class Program
{
    static Settings Load(string path)
    {
        var text = File.ReadAllText(path);
        ‸
        return null;
    }
}
`,
		Good: `JsonSerializer\.Deserialize|JsonConvert\.DeserializeObject`,
	},
}
