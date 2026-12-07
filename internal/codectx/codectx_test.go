package codectx

import (
	"reflect"
	"testing"
)

const pyFile = `import os
import numpy as np
import pandas as pd
from flask import Flask, request

app = Flask(__name__)

def clean_sales_data(path):
    df = pd.read_csv(path)
    df = df.dropna()
    total = pd.to_numeric(df["amount"])
    # cursor here
    return df
`

func TestPython(t *testing.T) {
	ctx := Read(pyFile, 12, "python")
	if ctx.Focus != "pandas" {
		t.Errorf("focus = %q, want pandas (used twice near the cursor); libraries %+v", ctx.Focus, ctx.Libraries)
	}
	if !ctx.Strong() {
		t.Error("two uses near the cursor should be strong enough for a web search")
	}
	var names []string
	for _, l := range ctx.Libraries {
		names = append(names, l.Name)
	}
	if !reflect.DeepEqual(names, []string{"pandas", "flask", "numpy"}) {
		t.Errorf("libraries = %v (os is standard library and skipped)", names)
	}
	if ctx.Function != "clean_sales_data" || !reflect.DeepEqual(ctx.Words, []string{"clean", "sales", "data"}) {
		t.Errorf("function = %q, words = %v", ctx.Function, ctx.Words)
	}
}

func TestNoFocusWhenNothingIsUsedNearby(t *testing.T) {
	code := "import pandas as pd\n\n" + "x = 1\n" + string(make([]byte, 0)) + "def bubble_sort(arr):\n    n = len(arr)\n"
	ctx := Read(code, 5, "python")
	if ctx.Focus != "" {
		t.Errorf("an import the code near the cursor doesn't use isn't a focus: %+v", ctx)
	}
	if ctx.Function != "bubble_sort" {
		t.Errorf("function = %q", ctx.Function)
	}
}

func TestJavaScript(t *testing.T) {
	code := `import React, { useState, useEffect } from 'react';
import axios from "axios";
import { helper } from './utils';
const fs = require('fs');

export const UserList = () => {
  const [users, setUsers] = useState([]);
  useEffect(() => {
    axios.get('/api/users').then(r => setUsers(r.data));
  }, []);
};`
	ctx := Read(code, 9, "javascript")
	var names []string
	for _, l := range ctx.Libraries {
		names = append(names, l.Name)
	}
	if !reflect.DeepEqual(names, []string{"react", "axios"}) || ctx.Focus != "react" {
		t.Errorf("libraries = %v, focus = %q (fs is built in, ./utils is the project's own)", names, ctx.Focus)
	}
	if ctx.Libraries[0].Tag != "reactjs" {
		t.Errorf("react's Stack Overflow tag is reactjs, got %q", ctx.Libraries[0].Tag)
	}
	if ctx.Function != "UserList" {
		t.Errorf("function = %q", ctx.Function)
	}
}

func TestGo(t *testing.T) {
	code := `package main

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

func setupRouter() *gin.Engine {
	r := gin.Default()
	r.GET("/ping", func(c *gin.Context) { fmt.Println("x") })
	return r
}`
	ctx := Read(code, 12, "go")
	if ctx.Focus != "gin" || ctx.Libraries[0].Tag != "go-gin" || len(ctx.Libraries) != 1 {
		t.Errorf("libraries = %+v (fmt and net/http are standard library)", ctx.Libraries)
	}
	if ctx.Function != "setupRouter" || !reflect.DeepEqual(ctx.Words, []string{"router"}) {
		t.Errorf("function = %q, words = %v", ctx.Function, ctx.Words)
	}
}

func TestRenames(t *testing.T) {
	ctx := Read("import cv2\nimg = cv2.imread('a.png')\n", 2, "python")
	if ctx.Focus != "opencv" {
		t.Errorf("cv2 is searched for as opencv: %+v", ctx.Libraries)
	}
}
