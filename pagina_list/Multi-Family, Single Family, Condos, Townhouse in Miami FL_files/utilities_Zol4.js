/**
 * Returns the given parameter from the current url
 * @param param
 * @returns {Array}
 */
function getUrlParam(param) {
    var qString = window.location.search.substring(1);
    var qParams = decodeURIComponent(qString).split('&');
    var result = [];

    for (var i = 0; i < qParams.length; i++) {
        var paramName = qParams[i].split('=');
        if (paramName[0].replace(/[0-9]/g, '') === param) {
            var obj = {
                name: paramName[0],
                value: paramName[1]
            };
            result.push(obj);
        }
    }

    return result;
}

/**
 * Accepts a comma seperated string of Lat/Lng values and returns an array
 * Optional reverse: reverses the order of the original input e.g. Lng,Lat returns Lat,Lng
 * @param string
 * @param reverse
 * @returns {Array}
 */
function latLngStringToArray(string, reverse)
{
    reverse = reverse || false;

    var array = string.split(',');
    var groups = [], i;

    for (i = 0; i < array.length; i += 2) {
        if(reverse) {
            groups.push(array.slice(i, i + 2).reverse());
        } else {
            groups.push(array.slice(i, i + 2));
        }

    }
    return groups;

}

/**
 * Accepts an HTML form object
 *          r(1+r)^n
 * mPI = p -------------
 *          (1+r)^n - 1
 * @param form
 * @returns {{mPayment: number, mPrincipalInt: number, mTaxes: number, mInsurance: number}}
 */
function calculateMortgage(form) {
    var data = {};

    form.serializeArray().map(function (x) {
        data[x.name] = (x.value) ? (parseFloat(x.value.replace(/[^0-9\.]+/g, ''))) : (0);
    });

    var mT = parseFloat((data.taxes / 12).toFixed(2));
    var mI = parseFloat((data.insurance / 12).toFixed(2));
    var n = parseFloat((data.term * 12).toFixed(2));
    var r = parseFloat((data.rate / 100.0) / 12);
    var p = parseFloat((data.principal - data.down).toFixed(2));
    var mPI = parseFloat((p * (r * (Math.pow(1 + r, n))) / ((Math.pow(1 + r, n)) - 1)).toFixed(2));

    return {
        mPayment: parseFloat((mPI + mT + mI).toFixed(2)),
        mPrincipalInt: mPI,
        mTaxes: mT,
        mInsurance: mI

    };
}

/**
 *
 * @param str
 * @returns {*|string}
 */
function toPascalCase(str) {

    var arr = str.split(/\s|_/);
    for (var i = 0, l = arr.length; i < l; i++) {
        arr[i] = arr[i].substr(0, 1).toUpperCase() +
            (arr[i].length > 1 ? arr[i].substr(1).toLowerCase() : "");
    }
    return arr.join("");

}

/**
 * Replace a URL parameter and reload
 */
function replaceParamReloadWindow(window, newParam, paramKey, removeParams, newHash) {

    removeParams = removeParams || "";
    newHash = newHash || "";

    var hash = 0;
    var href = window.location.href.split("#")[0].substring(0, window.location.href.indexOf('?'));
    hash = newHash ? newHash : window.location.href.split("#")[1];
    var qs = window.location.href.split("#")[0].substring(window.location.href.indexOf('?') + 1, window.location.href.length);

    if (removeParams.length > 0) {
        $.each(removeParams, function (index, value) {
            var finder = new RegExp("&?" + value + "=([^&]$|[^&]*)");

            qs = qs.replace(finder, "");
        });
    }

    qs = qs.replace(/&?page=([^&]$|[^&]*)/i, "");
    if (qs.indexOf(paramKey + '=') == -1) {

        if (qs === '') {
            qs = '?'
        } else {
            qs = qs + '&'
        }
        qs = qs + newParam;

    } else {

        var start = qs.indexOf(paramKey + "=");
        var end = qs.indexOf("&", start);
        if (end == -1) {
            end = qs.length;
        }
        var curParam = qs.substring(start, end);
        qs = qs.replace(curParam, newParam);

    }

    if (window.location.href.indexOf('?') == -1) {

        if (hash !== 0 && hash != null) {

            window.location.assign(href + 'index.php?' + newParam + "#" + hash);

        } else {

            window.location.assign(href + 'index.php?' + newParam);

        }
    } else {

        if (hash !== 0 && hash != null) {

            window.location.assign(href + '?' + qs + "#" + hash);

        } else {

            window.location.assign(href + '?' + qs);

        }
    }
}
/**
 * jQuery plugin to toggle disabled attribute
 */
(function ($) {
    $.fn.toggleDisabledAttr = function () {
        return this.each(function () {
            this.disabled = !this.disabled;
        });
    };
})(jQuery);

/**
 * jQuery plugin to detect if an element is in the viewport
 * Usage: $(element).isInView();
 * @returns {boolean}
 */
(function ($) {
    $.fn.isInView = function () {
        if($(this).length === 0) {
            return false;
        }
        var elTop = $(this).offset().top;
        var elBottom = elTop + $(this).outerHeight();
        var viewTop = $(window).scrollTop();
        var viewBottom = viewTop + $(window).height();
        return elBottom > viewTop && elTop < viewBottom;
    };
})(jQuery);

/**
 * jQuery plugin to format a phone number
 * Usage: $('#element').phoneFormat();
 */
(function ($) {
    $.fn.phoneFormat = function () {

        $(this).on('keyup', function (e) {

            if (this.value.charAt(0) === '1' || this.value.charAt(0) === '0') {
                $(this).val(this.value.replace(this.value.charAt(0), ''));
            }

            var input = $(this).val().replace(/[^0-9]+/g, '');
            var split = 0;
            var chunk = [];

            for (var i = 0; i < input.length; i += split) {
                split = (i <= 3) ? 3 : 4;
                chunk.push(input.substr(i, split));
            }

            $(this).val(function () {
                return chunk.join("-");
            });

        });

        $(this).attr('maxlength', '12');
    }
}(jQuery));

/**
 * jQuery plugin to check if an element exists and apply a callback.
 * Usage: $('.el').exists(callback)
 */
(function ($) {
    $.fn.exists = function(callback) {
        
        var args = [].slice.call(arguments, 1);

        if (this.length) {
            callback.call(this, args);
        }

        return this;
    };
    
}(jQuery));

/**
 * jQuery plugin to get css color values in hex instead of rgb
 * Usage: $('.el').bgColor() - get background color
 * $('.el').fgColor() - get foreground color
 */
(function ($) {
    function hex(x) {
        return ("0" + parseInt(x).toString(16)).slice(-2);
    }

    function rgb2hex(rgb) {
        rgb = rgb.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)(,\s*\d+\.*\d+)?\)$/);
        return "#" + hex(rgb[1]) + hex(rgb[2]) + hex(rgb[3]);
    }

    function getProperty(el, prop) {
        return $(el).css(prop) || '';
    }

    $.fn.bgColor = function () {
        var bgColor = getProperty(this.get(0), 'background-color');
        return (bgColor) ? rgb2hex(bgColor) : bgColor;
    };

    $.fn.fgColor = function () {
        var color = getProperty(this.get(0), 'color');
        return (color) ? rgb2hex(color) : color;
    }
})(jQuery);

/**
 * Javascript version of ucwords
 * Usage: string.ucwords();
 */
(function (window, document, undefined) {
    String.prototype.ucwords = function () {
        str = this.toLowerCase();
        return str.replace(/(^([a-zA-Z]))|([ -][a-zA-Z])/g,
            function (s) {
                return s.toUpperCase();
            });
    };
})(window, document);

(function ($, window, document, undefined) {
    String.prototype.kvGeocode = function (callback) {

        var cacheKey = this.replace(',', '').toLowerCase().trim().split(/\s+/).join('_');
        var url = location.protocol + '//' + location.host + '/ajax/util.php';
        var coords = {lat: null, lng: null};

        $.ajax({
            context: this,
            url: url,
            type: 'get',
            data: {
                action: 'get_coords',
                coords_key: cacheKey
            },

            success: function (data) {
                var result = $.parseJSON(data);
                if (result === null) {
                    new google.maps.Geocoder().geocode({
                        address: String(this)
                    }, function (data, status) {
                        if (status === google.maps.GeocoderStatus.OK) {

                            coords.lat = parseFloat(data[0].geometry.location.lat());
                            coords.lng = parseFloat(data[0].geometry.location.lng());

                            $.ajax({
                                context: this,
                                url: url,
                                type: 'post',
                                data: {
                                    action: 'cache_coords',
                                    coords_key: cacheKey,
                                    lat: coords.lat,
                                    lng: coords.lng
                                },

                            });
                            callback.call(this, coords);
                        }
                    });

                } else {
                    coords.lat = parseFloat(result.lat);
                    coords.lng = parseFloat(result.lng);
                    callback.call(this, coords);
                }

            },

        });
    };
})(jQuery, window, document);